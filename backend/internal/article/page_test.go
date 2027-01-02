package article

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/admin"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// 登録できるページを絞ることを確かめる。
// テストケースの一覧は Issue #66 の1月2日のコメント（PR 5）にある。名前の先頭の番号は、その一覧の番号。

// newTestService は、どの URL も登録できるページとして扱う Service を返す。
// httptest のサーバーの URL は 127.0.0.1 なので、本番の判定のままだと、どのテストも断られる。
func newTestService(pool *pgxpool.Pool, fetcher *Fetcher, maker questionMaker, limiter callLimiter) *Service {
	s := NewService(pool, fetcher, maker, limiter, admin.Checker{})
	s.isArticlePage = func(*url.URL) bool { return true }
	return s
}

func TestIsArticlePage(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{"1 Zenn の記事", "https://zenn.dev/alice/articles/abc-123_x", true},
		{"1 http でも通る", "http://zenn.dev/alice/articles/abc123", true},
		{"1 最後に / が付いていても通る", "https://zenn.dev/alice/articles/abc123/", true},
		{"1 ? や # が付いていても通る", "https://zenn.dev/alice/articles/abc123?utm_source=x#h", true},
		{"1 サイトの名前が大文字でも通る", "https://Zenn.dev/alice/articles/abc123", true},

		{"2 ほかのサイト", "https://example.com/alice/articles/abc123", false},
		{"2 Qiita は、公式の API に対応するまで断る", "https://qiita.com/alice/items/abc123", false},

		{"3 トップ", "https://zenn.dev/", false},
		{"3 トピック", "https://zenn.dev/topics/go", false},
		{"3 利用者", "https://zenn.dev/alice", false},
		{"3 記事の一覧", "https://zenn.dev/alice/articles/", false},
		{"3 本", "https://zenn.dev/alice/books/abc123", false},
		{"3 スクラップ", "https://zenn.dev/alice/scraps/abc123", false},
		{"3 記事の下のページ", "https://zenn.dev/alice/articles/abc123/edit", false},

		{"4 後ろに別のサイトが続く", "https://zenn.dev.evil.example/alice/articles/abc123", false},
		{"4 前に文字が付く", "https://evilzenn.dev/alice/articles/abc123", false},
		{"4 パスに zenn.dev がある", "https://evil.example/zenn.dev/alice/articles/abc123", false},
		{"4 @ の前に zenn.dev がある", "https://zenn.dev@evil.example/alice/articles/abc123", false},
		{"4 @ の前に文字がある", "https://evil@zenn.dev/alice/articles/abc123", false},
		{"4 ポートが付く", "https://zenn.dev:8080/alice/articles/abc123", false},
		{"4 .. で上のページを指す", "https://zenn.dev/alice/articles/..", false},
		{"4 エスケープした / で上のページを指す", "https://zenn.dev/alice/articles/..%2F..%2Ftopics", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(tt.url)
			if err != nil {
				t.Fatalf("url.Parse: %v", err)
			}
			if got := isArticlePage(u); got != tt.want {
				t.Errorf("isArticlePage(%q) = %t, want %t", tt.url, got, tt.want)
			}
		})
	}
}

// fakeWeb は、どのサイトへの要求も受ける、手元のサーバー。
// http://zenn.dev/... のような URL を、本番と同じ判定と転送の処理に通して確かめるのに使う。
type fakeWeb struct {
	fetcher *Fetcher

	mu       sync.Mutex
	requests []string // 受けた要求。「サイトの名前 + パス」の形
}

// newFakeWeb は、redirects にある URL なら転送し、missing にある URL なら 404 を、ほかの URL なら記事のページを返すサーバーを立てる。
// redirects のキーと missing は、「サイトの名前 + パス」の形で渡す。
func newFakeWeb(t *testing.T, redirects map[string]string, missing ...string) *fakeWeb {
	t.Helper()

	web := &fakeWeb{fetcher: newTestFetcher()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.Host + r.URL.Path
		web.mu.Lock()
		web.requests = append(web.requests, page)
		web.mu.Unlock()

		if to, ok := redirects[page]; ok {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		if slices.Contains(missing, page) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(fetchTestPage))
	}))
	t.Cleanup(srv.Close)

	// 名前を調べずに、どのサイトへの接続も、上のサーバーにつなぐ
	web.fetcher.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	return web
}

const adminTestGitHubID = 777

// insertTestUser は、GitHub の ID が githubID の利用者を入れて、利用者の ID を返す。
func insertTestUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, githubID int64) string {
	t.Helper()

	var id string
	err := pool.QueryRow(ctx, "INSERT INTO users (github_id, github_login) VALUES ($1, 'test') RETURNING id::text", githubID).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func TestRegisterByURLAllowedPages(t *testing.T) {
	const zennArticle = "http://zenn.dev/alice/articles/abc123"
	errLimit := errors.New("上限に達した")

	tests := []struct {
		name      string
		url       string
		asAdmin   bool              // 運営者として登録する
		noAdmin   bool              // 運営者の環境変数がない
		redirects map[string]string // 転送する URL
		missing   string            // 404 を返す URL
		limitErr  error             // 回数の上限に達しているときのエラー

		wantErr      error    // errors.Is で比べる。nil なら、登録できて、問いを作る
		wantNotFound bool     // 404 の *FetchError が返る
		wantRequests []string // サーバーが受けた要求
	}{
		{
			name: "1 Zenn の記事は登録できる", url: zennArticle + "?utm_source=x",
			wantRequests: []string{"zenn.dev/alice/articles/abc123"},
		},
		{name: "2 ほかのサイトは断る", url: "http://example.com/a", wantErr: ErrPageNotAllowed},
		{name: "3 Zenn でも、記事でないページは断る", url: "http://zenn.dev/topics/go", wantErr: ErrPageNotAllowed},
		{
			name: "5 ほかのサイトに転送されたら、つながずに断る", url: zennArticle,
			redirects: map[string]string{"zenn.dev/alice/articles/abc123": "http://evil.example/a"},
			wantErr:   ErrPageNotAllowed, wantRequests: []string{"zenn.dev/alice/articles/abc123"},
		},
		{
			name: "5 記事でないページに転送されたら、つながずに断る", url: zennArticle,
			redirects: map[string]string{"zenn.dev/alice/articles/abc123": "/topics/go"},
			wantErr:   ErrPageNotAllowed, wantRequests: []string{"zenn.dev/alice/articles/abc123"},
		},
		{
			name: "6 別の記事のページへの転送は通る", url: zennArticle,
			redirects:    map[string]string{"zenn.dev/alice/articles/abc123": "/bob/articles/abc123"},
			wantRequests: []string{"zenn.dev/alice/articles/abc123", "zenn.dev/bob/articles/abc123"},
		},
		{name: "9 回数を使い切っていても、ほかのサイトなら、サイトのエラーを返す", url: "http://example.com/a", limitErr: errLimit, wantErr: ErrPageNotAllowed},
		{name: "9 回数を使い切っていて、Zenn の記事なら、回数のエラーを返す", url: zennArticle, limitErr: errLimit, wantErr: errLimit},
		{
			name: "10 消された記事は、登録しない", url: zennArticle, missing: "zenn.dev/alice/articles/abc123",
			wantNotFound: true, wantRequests: []string{"zenn.dev/alice/articles/abc123"},
		},
		{name: "11 運営者は、ほかのサイトも登録できる", url: "http://example.com/a", asAdmin: true, wantRequests: []string{"example.com/a"}},
		{name: "11 運営者は、記事でないページも登録できる", url: "http://zenn.dev/topics/go", asAdmin: true, wantRequests: []string{"zenn.dev/topics/go"}},
		{
			name: "11 運営者は、ほかのサイトへの転送も通る", url: zennArticle, asAdmin: true,
			redirects:    map[string]string{"zenn.dev/alice/articles/abc123": "http://example.com/a"},
			wantRequests: []string{"zenn.dev/alice/articles/abc123", "example.com/a"},
		},
		{name: "13 運営者の環境変数がなければ、運営者も絞られる", url: "http://example.com/a", asAdmin: true, noAdmin: true, wantErr: ErrPageNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			pool := testdb.New(t)
			web := newFakeWeb(t, tt.redirects, tt.missing)
			maker := &fakeMaker{pool: pool}

			userID := insertTestUser(t, ctx, pool, 1)
			if tt.asAdmin {
				userID = insertTestUser(t, ctx, pool, adminTestGitHubID)
			}
			checker := admin.NewChecker(adminTestGitHubID)
			if tt.noAdmin {
				checker = admin.Checker{}
			}
			svc := NewService(pool, web.fetcher, maker, &fakeLimiter{err: tt.limitErr}, checker)

			_, err := svc.RegisterByURL(ctx, userID, tt.url)

			if tt.wantNotFound {
				var fe *FetchError
				if !errors.As(err, &fe) || fe.Kind != FetchBadStatus404 {
					t.Errorf("err = %v, want FetchBadStatus404", err)
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if !slices.Equal(web.requests, tt.wantRequests) {
				t.Errorf("受けた要求 = %q, want %q", web.requests, tt.wantRequests)
			}

			want := 1
			if tt.wantErr != nil || tt.wantNotFound {
				want = 0
			}
			if maker.calls != want {
				t.Errorf("Make calls = %d, want %d", maker.calls, want)
			}
			if got := countArticles(t, ctx, pool); got != int64(want) {
				t.Errorf("articles の行 = %d 件, want %d 件", got, want)
			}
		})
	}
}

func TestRegisterByURLAllowedPagesRegistered(t *testing.T) {
	// 運営者が前に登録した、ほかのサイトの記事
	const otherArticle = "https://example.com/a"

	t.Run("7 もう問いがある記事なら、ほかのサイトでも返る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		seeded := seedArticle(t, ctx, pool, otherArticle)
		markGenerated(t, ctx, pool, seeded.ID, "")
		svc := NewService(pool, newTestFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{}, admin.NewChecker(adminTestGitHubID))

		got, err := svc.RegisterByURL(ctx, insertTestUser(t, ctx, pool, 1), otherArticle)

		if err != nil || got.ID != seeded.ID {
			t.Errorf("RegisterByURL = %q, %v, want %q, nil", got.ID, err, seeded.ID)
		}
	})

	t.Run("8 まだ問いがない記事は、ほかのサイトなら断る。運営者なら作る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		seedArticle(t, ctx, pool, otherArticle)
		maker := &fakeMaker{pool: pool}
		svc := NewService(pool, newTestFetcher(), maker, &fakeLimiter{}, admin.NewChecker(adminTestGitHubID))

		_, err := svc.RegisterByURL(ctx, insertTestUser(t, ctx, pool, 1), otherArticle)
		if !errors.Is(err, ErrPageNotAllowed) || maker.calls != 0 {
			t.Errorf("ふつうの利用者：err = %v, Make calls = %d, want ErrPageNotAllowed, 0", err, maker.calls)
		}

		_, err = svc.RegisterByURL(ctx, insertTestUser(t, ctx, pool, adminTestGitHubID), otherArticle)
		if err != nil || maker.calls != 1 {
			t.Errorf("運営者：err = %v, Make calls = %d, want nil, 1", err, maker.calls)
		}
	})

	t.Run("12 サーバーの内側の宛先は、運営者でも断る", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		srv := newArticleServer(t) // 127.0.0.1 に立つ
		svc := NewService(pool, NewFetcher(), &fakeMaker{pool: pool}, &fakeLimiter{}, admin.NewChecker(adminTestGitHubID))

		_, err := svc.RegisterByURL(ctx, insertTestUser(t, ctx, pool, adminTestGitHubID), srv.URL+"/article")

		var fe *FetchError
		if !errors.As(err, &fe) || fe.Kind != FetchBlockedAddress {
			t.Errorf("err = %v, want FetchBlockedAddress", err)
		}
		if n := srv.calls.Load(); n != 0 {
			t.Errorf("サーバーへの要求 = %d 回, want 0 回", n)
		}
	})

	t.Run("14 運営者かを確かめられなければ、取りに行かず、断ったのとは別のエラーを返す", func(t *testing.T) {
		ctx := t.Context()
		pool := testdb.New(t)
		web := newFakeWeb(t, nil)
		svc := NewService(pool, web.fetcher, &fakeMaker{pool: pool}, &fakeLimiter{}, admin.NewChecker(adminTestGitHubID))

		// DB にいない利用者なので、GitHub の ID を読むところで失敗する
		_, err := svc.RegisterByURL(ctx, testUserID, "http://example.com/a")

		if err == nil || errors.Is(err, ErrPageNotAllowed) {
			t.Errorf("err = %v, want ErrPageNotAllowed とは別のエラー", err)
		}
		if len(web.requests) != 0 {
			t.Errorf("受けた要求 = %q, want なし", web.requests)
		}
	})
}

// 転送先を確かめる処理を入れても、標準の、転送をたどる回数の上限が残っていることを確かめる。
func TestFetchStopsEndlessRedirects(t *testing.T) {
	web := newFakeWeb(t, map[string]string{"zenn.dev/a": "/a"})

	_, err := web.fetcher.Fetch(t.Context(), "http://zenn.dev/a", nil)

	var fe *FetchError
	if !errors.As(err, &fe) || fe.Kind != FetchConnectFailed {
		t.Errorf("err = %v, want FetchConnectFailed", err)
	}
	if got := len(web.requests); got != 10 {
		t.Errorf("受けた要求 = %d 回, want 10 回", got)
	}
}
