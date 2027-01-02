// Command server は seidoku の API サーバー。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/admin"
	"github.com/peta-skr/seidoku/backend/internal/answer"
	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/httpapi"
	"github.com/peta-skr/seidoku/backend/internal/login"
	"github.com/peta-skr/seidoku/backend/internal/question"
	"github.com/peta-skr/seidoku/backend/internal/quota"
	"github.com/peta-skr/seidoku/backend/internal/session"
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
	// GitHub に seidoku を登録したときに決まる3つ。ないまま起動すると、だれかがログインするまで気づけないので、起動を失敗にする
	githubClientID := os.Getenv("GITHUB_CLIENT_ID")
	githubClientSecret := os.Getenv("GITHUB_CLIENT_SECRET")
	githubRedirectURL := os.Getenv("GITHUB_REDIRECT_URL")
	if githubClientID == "" || githubClientSecret == "" || githubRedirectURL == "" {
		return errors.New("GITHUB_CLIENT_ID, GITHUB_CLIENT_SECRET and GITHUB_REDIRECT_URL must be set")
	}
	monthlyLimit, err := monthlyCallLimit()
	if err != nil {
		return err
	}
	adminID, err := adminGitHubID()
	if err != nil {
		return err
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
	// 同じ limiter を2か所に渡す。service は記事を取りに行く前に確かめ、maker は LLM を呼ぶ直前に数える
	adminChecker := admin.NewChecker(adminID)
	limiter := quota.NewLimiter(pool, time.Now, quota.Config{MonthlyLimit: monthlyLimit, Admin: adminChecker})
	maker := question.NewMaker(generator, pool, limiter)
	service := article.NewService(pool, fetcher, maker, limiter, adminChecker)
	reader := question.NewReader(pool)
	h := httpapi.NewArticleHandler(service, reader)

	// 読みながら書いた答えの入り口
	answerHandler := httpapi.NewAnswerHandler(answer.NewService(pool))

	// ログインとログアウトの入り口
	loginHandler := httpapi.NewLoginHandler(
		login.NewService(pool, githubClientID, githubClientSecret, githubRedirectURL),
		session.NewService(pool, time.Now),
	)

	httpapi.RegisterRoutes(mux, h, answerHandler, loginHandler, writesOpen())

	// 全部の入り口にまとめて効かせるので、あとで足した入り口も守られる
	origin, err := originOf(githubRedirectURL)
	if err != nil {
		return fmt.Errorf("GITHUB_REDIRECT_URL: %w", err)
	}
	handler, err := httpapi.ProtectCrossOrigin(mux, origin)
	if err != nil {
		return err
	}

	// ReadHeaderTimeout は、ヘッダーをいつまでも送り終えない接続で、サーバーの接続を埋められないようにするため
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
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

// originOf は、rawURL のサイトの部分（https://example.com の形）を返す。
// GITHUB_REDIRECT_URL は、ログインのあとにブラウザが戻ってくる、このサイトの URL。
// その前半が、利用者が開いているサイトの住所になるので、別の環境変数を足さなくて済む。
func originOf(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("%q is not an absolute URL", rawURL)
	}
	return u.Scheme + "://" + u.Host, nil
}

// monthlyCallLimit は、全員で1か月に LLM を呼べる回数を、環境変数 MONTHLY_LLM_CALL_LIMIT から決める。なければ、既定の回数にする。
// 0以上の整数として読めない値は、エラーにする。黙って既定の回数で動くと、打ち間違いに気づけないため。0 なら、だれも登録できない。
func monthlyCallLimit() (int64, error) {
	value := os.Getenv("MONTHLY_LLM_CALL_LIMIT")
	if value == "" {
		return quota.DefaultMonthlyLimit, nil
	}
	limit, err := strconv.ParseInt(value, 10, 64)
	if err != nil || limit < 0 {
		return 0, fmt.Errorf("MONTHLY_LLM_CALL_LIMIT must be an integer of 0 or more: %q", value)
	}
	return limit, nil
}

// adminGitHubID は、運営者の GitHub の ID を、環境変数 ADMIN_GITHUB_ID から読む。この人だけは、1日の上限に入れず、どのサイトの記事でも登録できる。
// なければ 0 を返す。0 は運営者がいないことを表し、全員に1日の上限と、サイトの制限がかかる。
// ユーザー名を書いたときのように、正の整数として読めない値は、エラーにする。
func adminGitHubID() (int64, error) {
	value := os.Getenv("ADMIN_GITHUB_ID")
	if value == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("ADMIN_GITHUB_ID must be a positive integer (not a user name): %q", value)
	}
	return id, nil
}

// writesOpen は、書き込む入り口（記事の登録と、答えの記録）を開けるかを、環境変数 WRITES_OPEN から決める。
// 開けるのは、値が true のときだけ。設定を忘れても、打ち間違えても、閉じる側に倒れるようにするため。
func writesOpen() bool {
	return os.Getenv("WRITES_OPEN") == "true"
}
