package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/answer"
	"github.com/peta-skr/seidoku/backend/internal/session"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #66 の1月2日のコメント（PR 3）にある。サブテストの名前の先頭の番号は、その一覧の番号。

// testUserID は、偽の SessionService が返す、ログインしている利用者の ID。
const testUserID = "0193b3c4-8000-7000-8000-0000000000aa"

// asTestUser は、testUserID の利用者がログインしているものとして next を呼ぶ入り口を返す。
func asTestUser(next http.HandlerFunc) http.HandlerFunc {
	h := NewLoginHandler(&fakeLoginService{}, &fakeSessionService{userID: testUserID})
	return func(w http.ResponseWriter, r *http.Request) {
		addSessionCookie(r, "test-session")
		h.requireLogin(next)(w, r)
	}
}

// addSessionCookie は、r に、ログインの印を付ける。
func addSessionCookie(r *http.Request, token string) {
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
}

// loginTestServer は、本物の DB、答え、ログインの状態をつないだ、全部の入り口。記事の登録だけは偽物にする。
type loginTestServer struct {
	pool     *pgxpool.Pool
	sessions *session.Service
	articles *fakeArticleService
	handler  http.Handler
	now      time.Time // ログインの状態が見る、今の時刻
}

func newLoginTestServer(t *testing.T) *loginTestServer {
	t.Helper()

	s := &loginTestServer{pool: testdb.New(t), articles: &fakeArticleService{}, now: time.Now()}
	s.sessions = session.NewService(s.pool, func() time.Time { return s.now })

	mux := http.NewServeMux()
	RegisterRoutes(mux, NewArticleHandler(s.articles, &fakeQuestionService{}), NewAnswerHandler(answer.NewService(s.pool)),
		NewLoginHandler(&fakeLoginService{}, s.sessions), true)
	s.handler = mux
	return s
}

// login は、GitHub の ID が githubID の利用者を作り、その人の印を返す。
func (s *loginTestServer) login(t *testing.T, githubID int) string {
	t.Helper()

	var userID string
	err := s.pool.QueryRow(t.Context(),
		"INSERT INTO users (github_id, github_login) VALUES ($1, 'test') RETURNING id::text", githubID).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return s.newSession(t, userID)
}

// newSession は、userID の利用者の印をもう1つ作る。別の端末でログインしたことになる。
func (s *loginTestServer) newSession(t *testing.T, userID string) string {
	t.Helper()

	token, err := s.sessions.Create(t.Context(), userID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return token
}

// insertArticle は、問いが1つの記事を入れて、記事と問いの ID を返す。
func (s *loginTestServer) insertArticle(t *testing.T) (articleID, questionID string) {
	t.Helper()

	err := s.pool.QueryRow(t.Context(),
		`WITH a AS (
			INSERT INTO articles (final_url, source_url, title, content, content_hash)
			VALUES ('https://example.com/a', 'https://example.com/a', '題', '本文', 'hash') RETURNING id
		)
		INSERT INTO questions (article_id, position, body) SELECT id, 1, '問い' FROM a
		RETURNING article_id::text, id::text`,
	).Scan(&articleID, &questionID)
	if err != nil {
		t.Fatalf("insert article and question: %v", err)
	}
	return articleID, questionID
}

// serve は、token の印を付けた要求を1つ通す。token が空なら、印を付けない。
func (s *loginTestServer) serve(token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		addSessionCookie(req, token)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

// finish は、問いに text と答えて「終える」を押す。
func (s *loginTestServer) finish(t *testing.T, token, articleID, questionID, text string) {
	t.Helper()

	body := fmt.Sprintf(`{"answers": [{"question_id": %q, "answer": %q, "gave_up": false}]}`, questionID, text)
	rec := s.serve(token, http.MethodPost, "/articles/"+articleID+"/answers", body)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("Status code: %d, want 204\n本文: %s", rec.Code, rec.Body.String())
	}
}

// assertAnswer は、token の人に見える答えが want だけであることを確かめる。want が空なら、まだ終えていないことを確かめる。
func (s *loginTestServer) assertAnswer(t *testing.T, token, articleID, want string) {
	t.Helper()

	rec := s.serve(token, http.MethodGet, "/articles/"+articleID+"/answers", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("Status code: %d, want 200\n本文: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if want == "" {
		if !strings.Contains(body, `"finished_at":null`) || !strings.Contains(body, `"answers":[]`) {
			t.Errorf("本文 = %s, want まだ終えていない", body)
		}
		return
	}
	if strings.Count(body, `"question_id"`) != 1 || !strings.Contains(body, fmt.Sprintf(`"answer":%q`, want)) {
		t.Errorf("本文 = %s, want 答えが %q だけ", body, want)
	}
}

func (s *loginTestServer) countAnswers(t *testing.T, ctx context.Context) int {
	t.Helper()

	var n int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM question_answers").Scan(&n); err != nil {
		t.Fatalf("count answers: %v", err)
	}
	return n
}

func TestAnswersBelongToLoggedInUser(t *testing.T) {
	t.Run("1、2 終えた答えは、その人のものとして残り、ほかの人には見えない", func(t *testing.T) {
		s := newLoginTestServer(t)
		articleID, questionID := s.insertArticle(t)
		a, b := s.login(t, 1), s.login(t, 2)

		s.finish(t, a, articleID, questionID, "a の答え")
		s.assertAnswer(t, a, articleID, "a の答え")
		s.assertAnswer(t, b, articleID, "")

		// 片方だけが答えたときだと、いつも最初の人の答えを返すコードでも通ることがある
		s.finish(t, b, articleID, questionID, "b の答え")
		s.assertAnswer(t, a, articleID, "a の答え")
		s.assertAnswer(t, b, articleID, "b の答え")
	})

	t.Run("17、18 2つの端末で終えると、先の答えが残り、どちらの端末にも同じ答えが出る", func(t *testing.T) {
		s := newLoginTestServer(t)
		articleID, questionID := s.insertArticle(t)
		phone := s.login(t, 1)
		userID, err := s.sessions.Authenticate(t.Context(), phone)
		if err != nil {
			t.Fatalf("authenticate: %v", err)
		}
		pc := s.newSession(t, userID)

		s.finish(t, phone, articleID, questionID, "スマホの答え")
		s.finish(t, pc, articleID, questionID, "PC の答え")

		s.assertAnswer(t, phone, articleID, "スマホの答え")
		s.assertAnswer(t, pc, articleID, "スマホの答え")
	})
}

func TestRejectsNotLoggedIn(t *testing.T) {
	tokens := []struct {
		name  string
		token func(t *testing.T, s *loginTestServer) string
	}{
		{"3 印がない", func(t *testing.T, s *loginTestServer) string { return "" }},
		{"4 でたらめな印", func(t *testing.T, s *loginTestServer) string { return "detarame" }},
		{"4 期限が切れた印", func(t *testing.T, s *loginTestServer) string {
			token := s.login(t, 1)
			s.now = s.now.Add(31 * 24 * time.Hour)
			return token
		}},
	}

	for _, tt := range tokens {
		t.Run(tt.name, func(t *testing.T) {
			s := newLoginTestServer(t)
			articleID, questionID := s.insertArticle(t)
			token := tt.token(t, s)

			finishBody := fmt.Sprintf(`{"answers": [{"question_id": %q, "answer": "答え", "gave_up": false}]}`, questionID)
			for _, req := range []struct{ method, path, body string }{
				{http.MethodPost, "/articles", routesTestRegisterBody},
				{http.MethodPost, "/articles/" + articleID + "/answers", finishBody},
				{http.MethodGet, "/articles/" + articleID + "/answers", ""},
			} {
				rec := s.serve(token, req.method, req.path, req.body)
				assertErrorResponse(t, rec, http.StatusUnauthorized, "not_logged_in", "ログインが切れました。もう一度ログインしてください。")
			}

			if s.articles.called {
				t.Error("断ったのに、登録の処理が呼ばれた")
			}
			if n := s.countAnswers(t, t.Context()); n != 0 {
				t.Errorf("DB の答え = %d, want 0", n)
			}

			// 6 一覧、問い、要点は、ログインしていなくても見られる
			for _, path := range []string{"/articles", "/articles/" + articleID, "/articles/" + articleID + "/key-points"} {
				if rec := s.serve(token, http.MethodGet, path, ""); rec.Code != http.StatusOK {
					t.Errorf("GET %s: Status code: %d, want 200", path, rec.Code)
				}
			}
		})
	}

	t.Run("5 印を確かめるときに DB が失敗したら、500 を返す", func(t *testing.T) {
		called := false
		h := NewLoginHandler(&fakeLoginService{}, &fakeSessionService{err: errors.New("DB が落ちた")})
		next := h.requireLogin(func(w http.ResponseWriter, r *http.Request) { called = true })

		for name, handler := range map[string]http.HandlerFunc{"requireLogin": next, "Me": h.Me} {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			addSessionCookie(req, "test-session")
			rec := httptest.NewRecorder()
			handler(rec, req)
			t.Log(name)
			assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
		}
		if called {
			t.Error("確かめられなかったのに、中の処理が呼ばれた")
		}
	})
}

// 9 画面は、この返事を見て、ログインのボタンか、ログアウトのボタンかを決める。
func TestMe(t *testing.T) {
	tests := []struct {
		name   string
		userID string
		token  string
		want   string
	}{
		{"ログインしている", testUserID, "test-session", `{"user_id": "` + testUserID + `"}`},
		{"印が使えない", "", "test-session", `{"user_id": null}`},
		{"印がない", testUserID, "", `{"user_id": null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			if tt.token != "" {
				addSessionCookie(req, tt.token)
			}
			rec := httptest.NewRecorder()
			NewLoginHandler(&fakeLoginService{}, &fakeSessionService{userID: tt.userID}).Me(rec, req)

			assertJSONEqual(t, decodeGetResponse(t, rec), tt.want)
			// 残ると、ログアウトしたあとも、ログインしているように見える
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want %q", got, "no-store")
			}
		})
	}
}

func TestProtectCrossOrigin(t *testing.T) {
	const origin = "https://seidoku.example"

	tests := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		want    int // 断らないときは、偽の入り口が返す 204
	}{
		{"14 よそのサイトからの登録", http.MethodPost, "/articles", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"14 よそのサイトからの答え", http.MethodPost, "/articles/1/answers", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"14 よそのサイトからのログアウト", http.MethodPost, "/logout", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"14 Sec-Fetch-Site を送らない古いブラウザで、よそのサイトから", http.MethodPost, "/logout", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},

		{"15 自分の画面から", http.MethodPost, "/logout", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": origin}, http.StatusNoContent},
		// Next.js を通すと Host が変わるので、サイトを教えておかないと断られる
		{"15 古いブラウザで、自分の画面から", http.MethodPost, "/logout", map[string]string{"Origin": origin}, http.StatusNoContent},
		// GitHub から戻ってくるときは、よそのサイトからの GET になる。断ると、ログインできない
		{"GitHub から戻ってくる", http.MethodGet, "/login/callback", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
			handler, err := ProtectCrossOrigin(next, origin)
			if err != nil {
				t.Fatalf("ProtectCrossOrigin: %v", err)
			}

			req := httptest.NewRequest(tt.method, "http://localhost:8080"+tt.path, nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if tt.want == http.StatusForbidden {
				assertErrorResponse(t, rec, http.StatusForbidden, "cross_origin", apiErrCrossOrigin.message)
				return
			}
			if rec.Code != tt.want {
				t.Errorf("Status code: %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
