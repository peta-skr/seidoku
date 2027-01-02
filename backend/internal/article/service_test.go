package article

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

// fakeMaker は、questionMaker の偽物。LLM は呼ばず、呼ばれた回数と、渡された値を覚える。
type fakeMaker struct {
	pool *pgxpool.Pool
	err  error // Make が返すエラー。nil でなければ、DB には何も入れずに返す

	mu        sync.Mutex // 同時に登録するテストで、下の値への書き込みがぶつからないようにする
	calls     int        // Make が呼ばれた回数
	userID    string
	articleID string
	title     string
	content   string
}

func (m *fakeMaker) Make(ctx context.Context, userID, articleID, title, content string) error {
	m.mu.Lock()
	m.calls++
	m.userID = userID
	m.articleID = articleID
	m.title = title
	m.content = content
	m.mu.Unlock()

	if m.err != nil {
		return m.err
	}

	// 本物の係と同じように、DB の記事に「問いを作った日時」を入れる
	var id pgtype.UUID
	if err := id.Scan(articleID); err != nil {
		return err
	}
	_, err := db.New(m.pool).MarkQuestionsGenerated(ctx, db.MarkQuestionsGeneratedParams{ID: id})
	return err
}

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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		a, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		// 1回目の登録
		gotA, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		// 2回目の登録
		gotB, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		inputURL := "https://" + srv.Listener.Addr().String() + "/old"
		finalURL := "https://" + srv.Listener.Addr().String() + "/new"

		// 登録
		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/old")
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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		// 1回目の登録
		gotA, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		// 2回目の登録
		gotB, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/old")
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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		// クエリに壊れたエスケープ（%zz）があると、Normalize が ErrInvalidURL を返す
		_, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article?a=%zz")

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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		_, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")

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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/old")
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

		svc := newTestService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{})

		// i 番目の結果は results[i] と errs[i] に入れる。添字が別なので、ゴルーチンどうしで書き込みはぶつからない
		results := make([]Article, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				results[i], errs[i] = svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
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

	t.Run("11 新しい記事を登録すると、係が1回呼ばれ、日時の入った記事が返る", func(t *testing.T) {

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fetchTestPage))
		}))
		t.Cleanup(srv.Close)

		ctx := t.Context()

		pool := testdb.New(t)

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		// 係が1回だけ呼ばれたか
		if maker.calls != 1 {
			t.Errorf("Make calls = %d, want 1", maker.calls)
		}

		// 係に、利用者の ID、記事の ID、題、本文が渡ったか
		if maker.userID != testUserID {
			t.Errorf("Make に渡った userID = %q, want %q", maker.userID, testUserID)
		}
		if maker.articleID != got.ID {
			t.Errorf("Make に渡った articleID = %q, want %q（返った記事の ID）", maker.articleID, got.ID)
		}
		if maker.title != fetchTestTitle {
			t.Errorf("Make に渡った title = %q, want %q", maker.title, fetchTestTitle)
		}
		if !strings.Contains(maker.content, fetchTestSentence) {
			t.Errorf("Make に渡った content に %q が入っていない: %q", fetchTestSentence, maker.content)
		}

		// 返った記事に、日時が入っているか（入っていれば、DB を読み直している）
		if got.QuestionsGeneratedAt == nil {
			t.Errorf("QuestionsGeneratedAt = nil, want a time")
		}
	})

	t.Run("12 登録済みで、問いがある記事なら、係は呼ばれない", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)

		seeded := seedArticle(t, ctx, pool, srv.normalizedURL("/article"))
		markGenerated(t, ctx, pool, seeded.ID, "")

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		if maker.calls != 0 {
			t.Errorf("Make calls = %d, want 0", maker.calls)
		}
		if got.ID != seeded.ID {
			t.Errorf("ID = %q, want %q（前からある記事の ID）", got.ID, seeded.ID)
		}
		if got.QuestionsGeneratedAt == nil {
			t.Errorf("QuestionsGeneratedAt = nil, want a time")
		}
		if got.QuestionsFailureReason != "" {
			t.Errorf("QuestionsFailureReason = %q, want 空文字", got.QuestionsFailureReason)
		}
	})

	t.Run("13 登録済みで、理由が残っている記事なら、係は呼ばれず、同じ理由が返る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)

		seeded := seedArticle(t, ctx, pool, srv.normalizedURL("/article"))
		markGenerated(t, ctx, pool, seeded.ID, seedFailureReason)

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		if maker.calls != 0 {
			t.Errorf("Make calls = %d, want 0", maker.calls)
		}
		if got.ID != seeded.ID {
			t.Errorf("ID = %q, want %q（前からある記事の ID）", got.ID, seeded.ID)
		}
		if got.QuestionsFailureReason != seedFailureReason {
			t.Errorf("QuestionsFailureReason = %q, want %q", got.QuestionsFailureReason, seedFailureReason)
		}
	})

	t.Run("14 登録済みで、日時がない記事なら、取得せずに、DB の題と本文で問いを作る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)

		// 前回、API が混んでいて問いを作れなかった記事。日時も理由もない
		seeded := seedArticle(t, ctx, pool, srv.normalizedURL("/article"))

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		if n := srv.calls.Load(); n != 0 {
			t.Errorf("サーバーへの要求 = %d 回, want 0 回", n)
		}
		assertMadeFromSeeded(t, maker, seeded.ID)

		if got.ID != seeded.ID {
			t.Errorf("ID = %q, want %q（前からある記事の ID）", got.ID, seeded.ID)
		}
		if got.QuestionsGeneratedAt == nil {
			t.Errorf("QuestionsGeneratedAt = nil, want a time")
		}
	})

	t.Run("15 係がエラーを返したら、同じエラーが返り、記事の行は残る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)

		wantErr := errors.New("API が混んでいる")
		maker := &fakeMaker{pool: pool, err: wantErr}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		_, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}

		// 記事は残り、日時も理由もない。次に同じ URL を登録したときに、やり直せる（14）
		registered, err := db.New(pool).GetRegisteredArticle(ctx, srv.normalizedURL("/article"))
		if err != nil {
			t.Fatalf("GetRegisteredArticle: %v", err)
		}
		if registered.QuestionsGeneratedAt.Valid {
			t.Errorf("questions_generated_at = %v, want NULL", registered.QuestionsGeneratedAt.Time)
		}
		if registered.QuestionsFailureReason.Valid {
			t.Errorf("questions_failure_reason = %q, want NULL", registered.QuestionsFailureReason.String)
		}
	})

	t.Run("16 要求の context が取り消されていても、取得と係の呼び出しが、最後まで終わる", func(t *testing.T) {
		pool := testdb.New(t)
		srv := newArticleServer(t)

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		// 利用者がタブを閉じたのと同じ状態にしてから呼ぶ
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/article")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		if n := srv.calls.Load(); n != 1 {
			t.Errorf("サーバーへの要求 = %d 回, want 1 回", n)
		}
		if maker.calls != 1 {
			t.Errorf("Make calls = %d, want 1", maker.calls)
		}
		if got.QuestionsGeneratedAt == nil {
			t.Errorf("QuestionsGeneratedAt = nil, want a time")
		}
	})

	t.Run("17 取得に失敗したら、係は呼ばれない", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		t.Cleanup(srv.Close)

		pool := testdb.New(t)

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		_, err := svc.RegisterByURL(t.Context(), testUserID, srv.URL+"/article")

		var fe *FetchError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, want *FetchError", err)
		}
		if maker.calls != 0 {
			t.Errorf("Make calls = %d, want 0", maker.calls)
		}
	})

	t.Run("19 取得したら、日時がない前からの記事に当たったとき、DB の題と本文で問いを作る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t)

		// 前からある記事の題と本文は、今サーバーが返すページと違う（記事が書き換わった）
		seeded := seedArticle(t, ctx, pool, srv.normalizedURL("/article"))

		maker := &fakeMaker{pool: pool}
		svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

		// /old は初めて見る URL なので取得し、転送されて /article に着く
		got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/old")
		if err != nil {
			t.Fatalf("RegisterByURL: %v", err)
		}

		assertMadeFromSeeded(t, maker, seeded.ID)

		if got.ID != seeded.ID {
			t.Errorf("ID = %q, want %q（前からある記事の ID）", got.ID, seeded.ID)
		}
		if got.QuestionsGeneratedAt == nil {
			t.Errorf("QuestionsGeneratedAt = nil, want a time")
		}
	})

	t.Run("20 取得したら、問いか理由がもうある記事に当たったとき、係は呼ばれない", func(t *testing.T) {
		tests := []struct {
			name   string
			reason string // 記事に残っている、作れなかった理由。空なら、問いを作れた記事
		}{
			{name: "問いがある", reason: ""},
			{name: "理由が残っている", reason: seedFailureReason},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := t.Context()
				pool := testdb.New(t)
				srv := newArticleServer(t)

				seeded := seedArticle(t, ctx, pool, srv.normalizedURL("/article"))
				markGenerated(t, ctx, pool, seeded.ID, tt.reason)

				maker := &fakeMaker{pool: pool}
				svc := newTestService(pool, newTestFetcher(), maker, &fakeLimiter{})

				got, err := svc.RegisterByURL(ctx, testUserID, srv.URL+"/old")
				if err != nil {
					t.Fatalf("RegisterByURL: %v", err)
				}

				if maker.calls != 0 {
					t.Errorf("Make calls = %d, want 0", maker.calls)
				}
				if got.ID != seeded.ID {
					t.Errorf("ID = %q, want %q（前からある記事の ID）", got.ID, seeded.ID)
				}
				if got.QuestionsGeneratedAt == nil {
					t.Errorf("QuestionsGeneratedAt = nil, want a time")
				}
				if got.QuestionsFailureReason != tt.reason {
					t.Errorf("QuestionsFailureReason = %q, want %q", got.QuestionsFailureReason, tt.reason)
				}
			})
		}
	})

}

// 前からある記事として DB に入れる値。サーバーが返すページ（fetchTestPage）とは、題も本文も違う
const (
	seedTitle         = "前に取得したときの題"
	seedContent       = "前に取得したときの本文。"
	seedFailureReason = "この記事からは、問いを作れませんでした。"
)

// articleServer は、記事のページを返すサーバーと、受けた要求の回数。
type articleServer struct {
	*httptest.Server
	calls atomic.Int32
}

// newArticleServer は、/article で fetchTestPage を返し、/old を /article に転送するサーバーを立てる。
func newArticleServer(t *testing.T) *articleServer {
	t.Helper()

	s := &articleServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/article", func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(fetchTestPage))
	})
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		http.Redirect(w, r, "/article", http.StatusFound)
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)

	return s
}

// normalizedURL は、path の URL を、整えたあとの形（DB に入る形）で返す。
func (s *articleServer) normalizedURL(path string) string {
	return "https://" + s.Listener.Addr().String() + path
}

// seedArticle は、前からある記事を DB に入れて返す。問いを作った日時も、理由もない。
func seedArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, url string) Article {
	t.Helper()

	a, err := register(ctx, pool, registerParam{
		URL:       url,
		FinalURL:  url,
		SourceURL: url,
		Title:     seedTitle,
		Content:   seedContent,
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return a
}

// markGenerated は、記事に「問いを作った日時」を入れる。reason が空でなければ、作れなかった理由も入れる。
func markGenerated(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID, reason string) {
	t.Helper()

	var id pgtype.UUID
	if err := id.Scan(articleID); err != nil {
		t.Fatalf("scan article ID: %v", err)
	}
	rows, err := db.New(pool).MarkQuestionsGenerated(ctx, db.MarkQuestionsGeneratedParams{
		ID:            id,
		FailureReason: pgtype.Text{String: reason, Valid: reason != ""},
	})
	if err != nil {
		t.Fatalf("MarkQuestionsGenerated: %v", err)
	}
	if rows != 1 {
		t.Fatalf("MarkQuestionsGenerated: rows = %d, want 1", rows)
	}
}

// assertMadeFromSeeded は、係が1回だけ呼ばれ、seedArticle で入れた記事の ID、題、本文が渡ったことを確かめる。
func assertMadeFromSeeded(t *testing.T, maker *fakeMaker, articleID string) {
	t.Helper()

	if maker.calls != 1 {
		t.Errorf("Make calls = %d, want 1", maker.calls)
	}
	if maker.articleID != articleID {
		t.Errorf("Make に渡った articleID = %q, want %q", maker.articleID, articleID)
	}
	if maker.title != seedTitle {
		t.Errorf("Make に渡った title = %q, want %q（DB にある題）", maker.title, seedTitle)
	}
	if maker.content != seedContent {
		t.Errorf("Make に渡った content = %q, want %q（DB にある本文）", maker.content, seedContent)
	}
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
