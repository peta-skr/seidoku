// Command server は seidoku の API サーバー。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/answer"
	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/httpapi"
	"github.com/peta-skr/seidoku/backend/internal/question"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// run は、サーバーを起動して、止まるまで待つ。
// main と分けているのは、os.Exit が defer を実行しないため。run が return すれば、pool.Close などの defer が必ず走る。
func run() error {
	// Ctrl+C（SIGINT）か SIGTERM を受けると、ctx がキャンセルされる。下の select がそれを待つ
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is not set")
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "localhost:8080"
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	// New が成功しても、DB に届くとは限らない。起動の時点で確かめて、届かなければ起動を失敗にする
	if err := pool.Ping(ctx); err != nil {
		return err
	}

	mux := http.NewServeMux()

	// サーバーが動いているかを外から確かめる入り口。DB に届くことまで見る
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})

	// 記事の入り口。部品を内側から順に作り、外側の部品に渡す。
	// どれも起動時に1回だけ作り、リクエストのたびに同じものを使い回す
	fetcher := article.NewFetcher()
	// API の認証は SDK に任せる。環境変数 ANTHROPIC_API_KEY があればそれを、なければ ant auth login のサインインを使う。
	// どちらもなくても、サーバーは起動する。記事を登録したときに、問いの生成が失敗する
	generator := question.NewClaudeGenerator(anthropic.NewClient())
	maker := question.NewMaker(generator, pool)
	service := article.NewService(pool, fetcher, maker)
	reader := question.NewReader(pool)
	h := httpapi.NewArticleHandler(service, reader)
	mux.HandleFunc("POST /articles", h.Register)
	mux.HandleFunc("GET /articles/{id}", h.Get)
	mux.HandleFunc("GET /articles/{id}/key-points", h.KeyPoints)

	// 読みながら書いた答えの入り口
	answerHandler := httpapi.NewAnswerHandler(answer.NewService(pool))
	mux.HandleFunc("POST /articles/{id}/answers", answerHandler.Finish)
	mux.HandleFunc("GET /articles/{id}/answers", answerHandler.Get)

	// ReadHeaderTimeout は、ヘッダーをいつまでも送り終えない接続で、サーバーの接続を埋められないようにするため
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// ListenAndServe はサーバーが止まるまで戻らないので、別の goroutine で動かす。止まった理由は errCh に届く
	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", addr)
		errCh <- srv.ListenAndServe()
	}()

	// サーバーがエラーで止まるか、止める合図が来るまで、ここで待つ
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// 新しい接続を受けるのをやめ、処理の途中のリクエストが終わるのを最大10秒待つ。
	// ctx はもうキャンセルされているので、待つ時間を決める context は新しく作る
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
