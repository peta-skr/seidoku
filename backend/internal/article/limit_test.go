package article

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/question"
	"github.com/peta-skr/seidoku/backend/internal/quota"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// 回数の上限に達したときの、登録の流れを確かめる。
// テストケースの一覧は Issue #66 の1月2日のコメント（PR 4）にある。サブテストの名前の先頭の番号は、その一覧の番号。

// testUserID は、RegisterByURL に渡す利用者の ID。偽の係は DB を見ないので、DB にはいなくてよい。
const testUserID = "0193b3c4-8000-7000-8000-0000000000aa"

// fakeLimiter は、callLimiter の偽物。Check は、いつも err を返す。
type fakeLimiter struct {
	err error
}

func (l *fakeLimiter) Check(ctx context.Context, userID string) error {
	return l.err
}

func TestRegisterByURLLimit(t *testing.T) {
	errLimit := errors.New("上限に達した")

	t.Run("1 上限に達していたら、記事を取りに行かず、登録もしない", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)
		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{err: errLimit})

		_, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")

		if !errors.Is(err, errLimit) {
			t.Errorf("err = %v, want %v", err, errLimit)
		}
		if n := srv.calls.Load(); n != 0 {
			t.Errorf("サーバーへの要求 = %d 回, want 0 回", n)
		}
		if maker.calls != 0 {
			t.Errorf("Make calls = %d, want 0", maker.calls)
		}
		if n := countArticles(t, ctx, pool); n != 0 {
			t.Errorf("articles の行 = %d 件, want 0 件", n)
		}
	})

	t.Run("3 と 12 上限に達していても、もう問いがある記事は、登録でも、一覧でも、記事のページでも返る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)
		seeded := seedArticle(t, ctx, pool, srv.normalizedURL("/article"))
		markGenerated(t, ctx, pool, seeded.ID, "")
		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{err: errLimit})

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil || got.ID != seeded.ID {
			t.Errorf("RegisterByURL = %q, %v, want %q, nil", got.ID, err, seeded.ID)
		}
		if maker.calls != 0 {
			t.Errorf("Make calls = %d, want 0", maker.calls)
		}

		if got, err := svc.Get(ctx, seeded.ID); err != nil || got.ID != seeded.ID {
			t.Errorf("Get = %q, %v, want %q, nil", got.ID, err, seeded.ID)
		}
		if _, err := svc.List(ctx); err != nil {
			t.Errorf("List: %v", err)
		}
	})
}

// waitingGenerator は、release が閉じるまで返事をしない、LLM の偽物。
// 数える順番を間違えると、断るはずの登録までここで待つ。テストが止まったままにならないように、待つのは10秒までにする。
type waitingGenerator struct {
	calls   atomic.Int32
	started chan struct{} // Generate が呼ばれるたびに、1つ届く
	release chan struct{}
}

func (g *waitingGenerator) Generate(ctx context.Context, title, content string) (question.LLMResult, error) {
	g.calls.Add(1)
	g.started <- struct{}{}
	select {
	case <-g.release:
	case <-time.After(10 * time.Second):
	}
	return question.LLMResult{NotGeneratedReason: "問いにできる説明がありませんでした。"}, nil
}

// 8 と 2：問いができる前に続けて登録しても、3本で止まる。LLM だけを偽物にし、数える係と問いを作る係は本物を使う。
func TestRegisterByURLWhileGenerating(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)

	var fetched atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetched.Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(fetchTestPage))
	}))
	t.Cleanup(srv.Close)

	var user string
	if err := pool.QueryRow(ctx, "INSERT INTO users (github_id, github_login) VALUES (1, 'test') RETURNING id::text").Scan(&user); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	g := &waitingGenerator{started: make(chan struct{}, 5), release: make(chan struct{})}
	limiter := quota.NewLimiter(pool, time.Now, quota.Config{MonthlyLimit: 1400})
	svc := newTestService(pool, newTestFetcher(), question.NewMaker(g, pool, limiter), limiter)

	// 3本を、前の問いができるのを待たずに、続けて登録する
	done := make(chan error, 3)
	for i := range 3 {
		go func() {
			_, err := svc.RegisterByURL(ctx, user, fmt.Sprintf("%s/article-%d", srv.URL, i+1))
			done <- err
		}()
		select {
		case <-g.started:
		case err := <-done:
			t.Fatalf("%d 本目が、LLM を呼ばずに終わった: %v", i+1, err)
		case <-time.After(10 * time.Second):
			t.Fatalf("%d 本目で、LLM が呼ばれなかった", i+1)
		}
	}

	// 3本とも、まだ問いを作っている途中。4本目と5本目は断る
	for i := 4; i <= 5; i++ {
		if _, err := svc.RegisterByURL(ctx, user, fmt.Sprintf("%s/article-%d", srv.URL, i)); !errors.Is(err, quota.ErrDailyLimit) {
			t.Errorf("%d 本目 = %v, want quota.ErrDailyLimit", i, err)
		}
	}

	close(g.release)
	for range 3 {
		if err := <-done; err != nil {
			t.Errorf("先に始めた登録 = %v, want nil", err)
		}
	}
	if n := g.calls.Load(); n != 3 {
		t.Errorf("LLM を呼んだ回数 = %d, want 3", n)
	}
	if n := fetched.Load(); n != 3 {
		t.Errorf("サーバーへの要求 = %d 回, want 3 回", n)
	}

	// 3本とも問いを作れなかったが、使った3回は戻らない
	if _, err := svc.RegisterByURL(ctx, user, srv.URL+"/article-6"); !errors.Is(err, quota.ErrDailyLimit) {
		t.Errorf("問いを作れなかったあとの登録 = %v, want quota.ErrDailyLimit", err)
	}
}
