package article

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

func TestRegisterByURL(t *testing.T) {
	t.Run("新しい URL を登録すると、記事が返り、DB に入る", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		wantURL := "https://" + srv.Listener.Addr().String() + "/article"

		ctx := t.Context()

		pool := testdb.New(t)
		q := db.New(pool)

		svc := NewService(pool, newTestFetcher())

		a, err := svc.RegisterByURL(ctx, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		if a.Title != fetchTestTitle {
			t.Errorf("Title = %q, want %q", a.Title, fetchTestTitle)
		}

		// 入力 URL が、整えた形で article_urls に入り、返った記事を指しているか
		ra, err := q.GetRegisteredArticle(ctx, wantURL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", wantURL, err)
		}
		if a.ID != ra.ID.String() {
			t.Errorf("GetRegisteredArticle(%q): ID = %q, want %q（返った記事の ID）", wantURL, ra.ID.String(), a.ID)
		}

	})

	t.Run("登録済みの URL なら取得しない", func(t *testing.T) {

		var calls atomic.Int32

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		pool := testdb.New(t)

		svc := NewService(pool, newTestFetcher())

		// 1回目の登録
		gotA, err := svc.RegisterByURL(ctx, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		// 2回目の登録
		gotB, err := svc.RegisterByURL(ctx, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		n := calls.Load()

		if n != 1 {
			t.Errorf("2回目の登録の後: サーバーへの要求 = %d 回, want 1 回", n)
		}

		if gotA.ID != gotB.ID {
			t.Errorf("RegisterByURL: ID = %q, want %q", gotB.ID, gotA.ID)
		}

	})

	t.Run("転送された場合、入力 URL と final_url が別の値で入る", func(t *testing.T) {

		mux := http.NewServeMux()
		mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/new", http.StatusFound)
		})
		mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		})

		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		ctx := t.Context()

		pool := testdb.New(t)
		q := db.New(pool)

		svc := NewService(pool, newTestFetcher())

		inputURL := "https://" + srv.Listener.Addr().String() + "/old"
		finalURL := "https://" + srv.Listener.Addr().String() + "/new"

		// 登録
		got, err := svc.RegisterByURL(ctx, srv.URL+"/old")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		// 登録した記事情報を取得
		byInput, err := q.GetRegisteredArticle(ctx, inputURL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", inputURL, err)
		}
		if got.ID != byInput.ID.String() {
			t.Errorf("GetRegisteredArticle(%q): ID = %q, want %q（返った記事の ID）", inputURL, byInput.ID.String(), got.ID)
		}

		byFinal, err := q.GetArticleByFinalURL(ctx, finalURL)
		if err != nil {
			t.Fatalf("GetArticleByFinalURL(%q): %v", finalURL, err)
		}

		if got.ID != byFinal.ID.String() {
			t.Errorf("GetArticleByFinalURL(%q): ID = %q, want %q（返った記事の ID）", finalURL, byFinal.ID.String(), got.ID)
		}

		// source_url には、転送先の URL が、整える前のまま入る。
		// final_url は https:// に整えてあるが、こちらは実際に取得した http:// のまま
		wantSourceURL := srv.URL + "/new"
		sourceURL := selectSourceURL(t, ctx, pool, got.ID)
		if sourceURL != wantSourceURL {
			t.Errorf("source_url = %q, want %q（転送先の、整える前の URL）", sourceURL, wantSourceURL)
		}

	})

	t.Run("final_url で前からある記事に当たる", func(t *testing.T) {

		mux := http.NewServeMux()
		// 前からある記事のページ。1回目はここを直接登録する
		mux.HandleFunc("/article", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		})
		// 別の入力 URL。転送されて、同じ /article に着く
		mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/article", http.StatusFound)
		})

		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		// DB に入るのは整えたあとの形なので、確認にはこちらを使う
		otherURL := "https://" + srv.Listener.Addr().String() + "/old"

		ctx := t.Context()

		pool := testdb.New(t)
		q := db.New(pool)

		svc := NewService(pool, newTestFetcher())

		// 1回目の登録
		gotA, err := svc.RegisterByURL(ctx, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		// 2回目の登録
		gotB, err := svc.RegisterByURL(ctx, srv.URL+"/old")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		if gotA.ID != gotB.ID {
			t.Errorf("RegisterByURL: ID = %q, want %q", gotB.ID, gotA.ID)
		}

		// 登録した記事情報を取得
		byOtherURL, err := q.GetRegisteredArticle(ctx, otherURL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", otherURL, err)
		}
		if gotA.ID != byOtherURL.ID.String() {
			t.Errorf("GetRegisteredArticle(%q): ID = %q, want %q（返った記事の ID）", otherURL, byOtherURL.ID.String(), gotA.ID)
		}

	})

	t.Run("入力 URL を整えられないときは、取得も登録もしない", func(t *testing.T) {

		// 取得しないことを確かめられるよう、要求の回数を数えておく
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		pool := testdb.New(t)

		svc := NewService(pool, newTestFetcher())

		// クエリに壊れたエスケープ（%zz）があると、Normalize が ErrInvalidURL を返す
		_, err := svc.RegisterByURL(ctx, srv.URL+"/article?a=%zz")

		if !errors.Is(err, urlnorm.ErrInvalidURL) {
			t.Errorf("err = %v, want urlnorm.ErrInvalidURL", err)
		}

		n := calls.Load()

		if n != 0 {
			t.Errorf("サーバーへの要求 = %d 回, want 0 回", n)
		}

	})

	t.Run("取得に失敗したときは、登録しない", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		pool := testdb.New(t)

		svc := NewService(pool, newTestFetcher())

		_, err := svc.RegisterByURL(ctx, srv.URL+"/article")

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, want *FetchError", err)
		}

		if fe.Kind != FetchBadStatus404 {
			t.Errorf("Kind = %v, want FetchBadStatus404", fe.Kind)
		}

	})

	t.Run("取得したときの URL を整えられないときは、整える前の値で登録する", func(t *testing.T) {

		mux := http.NewServeMux()
		// 転送先のクエリに ; がある。取得はできるが、Normalize は ErrInvalidURL を返す
		mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/new?a=1;b=2", http.StatusFound)
		})
		mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		})

		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		// final_url には整える前の値が入るので、http:// のまま、; も残る
		rawFinalURL := srv.URL + "/new?a=1;b=2"

		ctx := t.Context()

		pool := testdb.New(t)

		svc := NewService(pool, newTestFetcher())

		got, err := svc.RegisterByURL(ctx, srv.URL+"/old")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		q := db.New(pool)
		byRawFinalURL, err := q.GetArticleByFinalURL(ctx, rawFinalURL)
		if err != nil {
			t.Fatalf("GetArticleByFinalURL(%q): %v", rawFinalURL, err)
		}

		if got.ID != byRawFinalURL.ID.String() {
			t.Errorf("GetArticleByFinalURL(%q): ID = %q, want %q（返った記事の ID）", rawFinalURL, byRawFinalURL.ID.String(), got.ID)
		}
	})

	t.Run("同じ URL を同時に登録すると、どれも同じ記事が返る", func(t *testing.T) {

		const n = 2

		// n 個の要求がそろうまで、どの応答も返さない。
		// こうしないと、1つ目の登録が終わってから2つ目が「登録済み」で返り、同時の登録にならない
		var calls atomic.Int32
		ready := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == n {
				close(ready)
			}
			select {
			case <-ready:
			case <-time.After(5 * time.Second):
				// そろわなかったときに、テストが止まったままにならないように
			}
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		pool := testdb.New(t)

		svc := NewService(pool, newTestFetcher())

		// i 番目の結果は results[i] と errs[i] に入れる。添字が別なので、ゴルーチンどうしで書き込みはぶつからない
		results := make([]Article, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				results[i], errs[i] = svc.RegisterByURL(ctx, srv.URL+"/article")
			})
		}
		wg.Wait()

		for i, err := range errs {
			if err != nil {
				t.Fatalf("%d 番目の RegisterByURL: %v", i, err)
			}
		}

		q := db.New(pool)
		wantURL := "https://" + srv.Listener.Addr().String() + "/article"
		ra, err := q.GetRegisteredArticle(ctx, wantURL)
		if err != nil {
			t.Fatalf("GetRegisteredArticle(%q): %v", wantURL, err)
		}

		for i, result := range results {
			if result.ID != ra.ID.String() {
				t.Errorf("%d 番目の RegisterByURL: ID = %q, want %q（DB の記事の ID）", i, result.ID, ra.ID.String())
			}
		}

		cnt := countArticles(t, ctx, pool)

		if cnt != 1 {
			t.Errorf("articles の行 = %d 件, want 1 件", cnt)
		}

	})

}

// countArticles は、articles の行の数を DB から直接数える。
func countArticles(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int64 {
	t.Helper()

	var count int64
	err := pool.QueryRow(ctx,
		"SELECT count(*) FROM articles",
	).Scan(&count)
	if err != nil {
		t.Fatalf("count articles: %v", err)
	}

	return count
}
