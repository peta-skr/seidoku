package login

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #66 にある。サブテストの名前の先頭の番号は、その一覧の番号。

// testRedirectURL は、GitHub から戻ってくる URL。
const testRedirectURL = "https://seidoku.example/api/login/callback"

// loginConcurrentRounds は、同時に呼ぶテストをくり返す回数。
// 2つがちょうど重なるかは運なので、1回だけだと、間違ったコードでも通ることがある。
const loginConcurrentRounds = 20

// countUsers は、DB に入っている利用者の人数を返す。
func countUsers(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}

	return count
}

// selectGithubLogin は、DB に入っている、その利用者の GitHub のユーザー名を返す。
func selectGithubLogin(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID string) string {
	t.Helper()

	var githubLogin string
	if err := pool.QueryRow(ctx, "SELECT github_login FROM users WHERE id = $1", userID).Scan(&githubLogin); err != nil {
		t.Fatalf("select github_login: %v", err)
	}

	return githubLogin
}

func TestFindOrCreateUser(t *testing.T) {
	t.Run("9 初めての人は、利用者が一人増える", func(t *testing.T) {
		pool := testdb.New(t)
		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		ctx := t.Context()

		beforeCount := countUsers(t, ctx, pool)

		user, err := s.findOrCreateUser(ctx, 1, "test")
		if err != nil {
			t.Fatalf("findOrCreateUser: %v", err)
		}

		afterCount := countUsers(t, ctx, pool)

		if afterCount != beforeCount+1 {
			t.Errorf("users = %d, want %d", afterCount, beforeCount+1)
		}

		// 返ってきた ID が、今入れた人のものかを、名前で確かめる。
		userName := selectGithubLogin(t, ctx, pool, user)
		if userName != "test" {
			t.Errorf("github_login = %q, want %q", userName, "test")
		}
	})

	t.Run("10 2回目の人は、利用者が増えず、前と同じ人になる", func(t *testing.T) {
		pool := testdb.New(t)
		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		ctx := t.Context()

		first, err := s.findOrCreateUser(ctx, 1, "test")
		if err != nil {
			t.Fatalf("first findOrCreateUser: %v", err)
		}

		beforeCount := countUsers(t, ctx, pool)

		second, err := s.findOrCreateUser(ctx, 1, "test")
		if err != nil {
			t.Fatalf("second findOrCreateUser: %v", err)
		}

		afterCount := countUsers(t, ctx, pool)

		if afterCount != beforeCount {
			t.Errorf("users = %d, want %d", afterCount, beforeCount)
		}

		if second != first {
			t.Errorf("id = %s, want %s", second, first)
		}
	})

	t.Run("11 利用者が2人いるとき、GitHub が返した ID の人としてログインする", func(t *testing.T) {
		pool := testdb.New(t)
		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		ctx := t.Context()

		userA, err := s.findOrCreateUser(ctx, 1, "a")
		if err != nil {
			t.Fatalf("findOrCreateUser(a): %v", err)
		}
		userB, err := s.findOrCreateUser(ctx, 2, "b")
		if err != nil {
			t.Fatalf("findOrCreateUser(b): %v", err)
		}

		// 2人が同じ ID だと、下の比べ方では、違う人を返しても気づけない
		if userA == userB {
			t.Fatalf("a and b have the same id %s, want different users", userA)
		}

		// 片方だけだと、いつも最後に入れた人を返すコードでも通ることがある。両方を確かめる
		gotA, err := s.findOrCreateUser(ctx, 1, "a")
		if err != nil {
			t.Fatalf("findOrCreateUser(a) again: %v", err)
		}
		if gotA != userA {
			t.Errorf("id of a = %s, want %s", gotA, userA)
		}

		gotB, err := s.findOrCreateUser(ctx, 2, "b")
		if err != nil {
			t.Fatalf("findOrCreateUser(b) again: %v", err)
		}
		if gotB != userB {
			t.Errorf("id of b = %s, want %s", gotB, userB)
		}
	})

	t.Run("12 ユーザー名を変えた人も、利用者が増えず、前と同じ人になる。github_login は、新しい名前に変わる", func(t *testing.T) {
		pool := testdb.New(t)
		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		ctx := t.Context()

		user, err := s.findOrCreateUser(ctx, 1, "test")
		if err != nil {
			t.Fatalf("findOrCreateUser: %v", err)
		}

		beforeCount := countUsers(t, ctx, pool)

		user2, err := s.findOrCreateUser(ctx, 1, "test2")
		if err != nil {
			t.Fatalf("findOrCreateUser: %v", err)
		}

		afterCount := countUsers(t, ctx, pool)

		if afterCount != beforeCount {
			t.Errorf("users = %d, want %d", afterCount, beforeCount)
		}

		if user != user2 {
			t.Errorf("id = %s, want %s", user2, user)
		}

		// ユーザー名が、新しいものに変わったかを確かめる。
		userName := selectGithubLogin(t, ctx, pool, user)
		if userName != "test2" {
			t.Errorf("github_login = %q, want %q", userName, "test2")
		}
	})

	// 前の人は、GitHub で名前を変えてから、seidoku にまだ来ていない。
	// DB には前の人の古い名前が残っているので、名前で探すコードだと、別の人が前の人としてログインしてしまう。
	t.Run("13 空いたユーザー名を取った別の人は、新しい利用者になる", func(t *testing.T) {
		pool := testdb.New(t)
		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		ctx := t.Context()

		oldUser, err := s.findOrCreateUser(ctx, 1, "test")
		if err != nil {
			t.Fatalf("findOrCreateUser(old user): %v", err)
		}

		beforeCount := countUsers(t, ctx, pool)

		newUser, err := s.findOrCreateUser(ctx, 2, "test")
		if err != nil {
			t.Fatalf("findOrCreateUser(new user): %v", err)
		}

		afterCount := countUsers(t, ctx, pool)

		if afterCount != beforeCount+1 {
			t.Errorf("users = %d, want %d", afterCount, beforeCount+1)
		}

		if newUser == oldUser {
			t.Errorf("id = %s, want a new user", newUser)
		}
	})

	t.Run("14 初めての人が、2つのタブで同時にログインしても、増える利用者は1人だけで、どちらのタブもログインできる", func(t *testing.T) {
		pool := testdb.New(t)
		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		ctx := t.Context()

		for i := range loginConcurrentRounds {
			// 毎回、まだ来たことのない人にする
			githubID := int64(i + 1)
			beforeCount := countUsers(t, ctx, pool)

			// start を閉じるまで、2つの goroutine を待たせておく。閉じると、2つが同時に動き出す
			start := make(chan struct{})
			var wg sync.WaitGroup
			// goroutine の中では t.Fatal を呼べないので、結果をここに持ち帰る。2つは別々の要素に書く
			var users [2]string
			var errs [2]error

			for tab := range 2 {
				wg.Go(func() {
					<-start
					users[tab], errs[tab] = s.findOrCreateUser(ctx, githubID, "test")
				})
			}

			close(start)
			wg.Wait()

			// どちらのタブも、エラーにならない
			for tab, err := range errs {
				if err != nil {
					t.Errorf("round %d: tab %d: findOrCreateUser: %v", i+1, tab+1, err)
				}
			}

			if users[0] != users[1] {
				t.Errorf("round %d: ids = %s and %s, want the same user", i+1, users[0], users[1])
			}

			if afterCount := countUsers(t, ctx, pool); afterCount != beforeCount+1 {
				t.Errorf("round %d: users = %d, want %d", i+1, afterCount, beforeCount+1)
			}
		}
	})
}

func TestAuthURL(t *testing.T) {
	// PKCE の決まり（RFC 7636）の付録 B にある、文字列とハッシュの組。
	// ハッシュをここで計算すると、計算のしかたを間違えても、一緒に間違って通ってしまう
	const (
		verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	)

	s := NewService(nil, "test-client-id", "test-client-secret", testRedirectURL)

	got, err := url.Parse(s.AuthURL("test-state", verifier))
	if err != nil {
		t.Fatalf("parse AuthURL: %v", err)
	}

	query := got.Query()
	got.RawQuery = ""
	if want := "https://github.com/login/oauth/authorize"; got.String() != want {
		t.Errorf("url = %q, want %q", got, want)
	}

	// 付いているものを全部比べるので、余分なものが付いても落ちる。
	// 19 verifier そのものは入らない。23 scope は付かない
	want := url.Values{
		"response_type":         {"code"},
		"client_id":             {"test-client-id"},
		"redirect_uri":          {testRedirectURL},
		"state":                 {"test-state"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	if !reflect.DeepEqual(query, want) {
		t.Errorf("query:\n got %v\nwant %v", query, want)
	}
}

// 部品のテストは、TestExchangeCode、TestFetchGithubUser、TestFindOrCreateUser にある。
// ここでは、前の関数が返したものが次の関数に渡ることと、途中で失敗したら、そこで止まることを見る。
func TestLogin(t *testing.T) {
	t.Run("成功", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
			// どちらも string なので、渡す順を間違えてもビルドは通る
			if got, want := r.PostFormValue("code"), "test-code"; got != want {
				t.Errorf("code = %q, want %q", got, want)
			}
			if got, want := r.PostFormValue("code_verifier"), "test-verifier"; got != want {
				t.Errorf("code_verifier = %q, want %q", got, want)
			}

			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(githubTestTokenJSON))
		})
		mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
			// /token で渡したアクセストークンが届く
			if got, want := r.Header.Get("Authorization"), "Bearer test-token"; got != want {
				t.Errorf("Authorization = %q, want %q", got, want)
			}

			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(githubTestUserJSON))
		})
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		pool := testdb.New(t)
		ctx := t.Context()

		s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
		s.oauth.Endpoint.TokenURL = srv.URL + "/token"
		s.githubURL = srv.URL + "/user"

		user, err := s.Login(ctx, "test-code", "test-verifier")
		if err != nil {
			t.Fatalf("Login: %v", err)
		}

		// 返ってきた ID の人に、GitHub が返した ID とユーザー名が入っている
		var githubID int64
		if err := pool.QueryRow(ctx, "SELECT github_id FROM users WHERE id = $1", user).Scan(&githubID); err != nil {
			t.Fatalf("select github_id: %v", err)
		}
		if githubID != 5 {
			t.Errorf("github_id = %d, want 5", githubID)
		}
		if got := selectGithubLogin(t, ctx, pool, user); got != "test" {
			t.Errorf("github_login = %q, want %q", got, "test")
		}
	})

	t.Run("4 GitHub に聞いて失敗したら、エラーを返し、利用者は増えない", func(t *testing.T) {
		tests := []struct {
			name       string
			tokenBody  string
			userStatus int
		}{
			{"コードが違う", `{"error": "bad_verification_code"}`, http.StatusOK},
			{"だれかを聞いて、500 が返る", githubTestTokenJSON, http.StatusInternalServerError},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				// /user の中身は、いつも成功のときと同じにする。
				// 前の失敗を見落として先へ進むコードだと、利用者ができて、下の確かめで分かる
				mux := http.NewServeMux()
				mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(tt.tokenBody))
				})
				mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tt.userStatus)
					w.Write([]byte(githubTestUserJSON))
				})
				srv := httptest.NewServer(mux)
				t.Cleanup(srv.Close)

				pool := testdb.New(t)
				ctx := t.Context()

				s := NewService(pool, "test-client-id", "test-client-secret", testRedirectURL)
				s.oauth.Endpoint.TokenURL = srv.URL + "/token"
				s.githubURL = srv.URL + "/user"

				beforeCount := countUsers(t, ctx, pool)

				user, err := s.Login(ctx, "test-code", "test-verifier")
				if err == nil {
					t.Errorf("id = %q, err = nil, want an error", user)
				}

				if afterCount := countUsers(t, ctx, pool); afterCount != beforeCount {
					t.Errorf("users = %d, want %d", afterCount, beforeCount)
				}
			})
		}
	})
}
