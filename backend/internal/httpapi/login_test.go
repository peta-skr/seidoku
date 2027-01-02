package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/session"
)

// テストケースの一覧は Issue #66 にある。サブテストの名前の先頭の番号は、その一覧の番号。

// loginTestAuthURL は、fakeLoginService が返す GitHub の画面の URL。
const loginTestAuthURL = "https://github.example/authorize?client_id=test"

// fakeLoginService は LoginService の偽物。渡された値を覚えておき、決めておいた利用者の ID やエラーを返す。
// AuthURL は、いつも loginTestAuthURL を返す。
type fakeLoginService struct {
	userID string // Login が返す利用者の ID
	err    error  // Login が返すエラー
	called bool   // Login が呼ばれたか

	gotState    string
	gotCode     string
	gotVerifier string
}

func (f *fakeLoginService) AuthURL(state, verifier string) string {
	f.gotState, f.gotVerifier = state, verifier
	return loginTestAuthURL
}

func (f *fakeLoginService) Login(ctx context.Context, code, verifier string) (string, error) {
	f.called = true
	f.gotCode, f.gotVerifier = code, verifier
	return f.userID, f.err
}

// fakeSessionService は SessionService の偽物。渡された値を覚えておき、決めておいた印、利用者、エラーを返す。
type fakeSessionService struct {
	token    string // Create が返す印
	userID   string // Authenticate が返す利用者の ID
	err      error  // どのメソッドも返すエラー
	called   bool   // Create か Delete が呼ばれたか
	gotUser  string
	gotToken string
}

func (f *fakeSessionService) Create(ctx context.Context, userID string) (string, error) {
	f.called = true
	f.gotUser = userID
	return f.token, f.err
}

// Authenticate は、userID の利用者がログインしているものとして返す。userID が空なら、使えない印だったことにする。
func (f *fakeSessionService) Authenticate(ctx context.Context, token string) (string, error) {
	f.gotToken = token
	if f.err != nil {
		return "", f.err
	}
	if f.userID == "" {
		return "", session.ErrSessionNotFound
	}
	return f.userID, nil
}

func (f *fakeSessionService) Delete(ctx context.Context, token string) error {
	f.called = true
	f.gotToken = token
	return f.err
}

// serveStart は、GET /login を、本番と同じパターンで登録した mux に通す。query は、URL の ? から後ろ。
func serveStart(s LoginService, query string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", NewLoginHandler(s, &fakeSessionService{}).Start)

	req := httptest.NewRequest(http.MethodGet, "/login"+query, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// loginStartCookie は、返事に付いた Cookie を返す。ちょうど1つでなければ、テストを止める。
func loginStartCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("Cookie の数 = %d, want 1", len(cookies))
	}
	return cookies[0]
}

// loginStartValues は、返事に付いた Cookie の中身を、1つずつに分けて返す。
func loginStartValues(t *testing.T, rec *httptest.ResponseRecorder) url.Values {
	t.Helper()

	v, err := url.ParseQuery(loginStartCookie(t, rec).Value)
	if err != nil {
		t.Fatalf("Cookie の中身を読めない: %v", err)
	}
	return v
}

func TestStart(t *testing.T) {
	t.Run("1 GitHub の画面に移る", func(t *testing.T) {
		rec := serveStart(&fakeLoginService{}, "?return_to=/articles/123")

		if rec.Code != http.StatusFound {
			t.Errorf("Status code: %d, want 302", rec.Code)
		}
		if got := rec.Header().Get("Location"); got != loginTestAuthURL {
			t.Errorf("Location = %q, want %q", got, loginTestAuthURL)
		}
	})

	t.Run("25 合言葉などを入れる Cookie に、守りの印が付いている", func(t *testing.T) {
		c := loginStartCookie(t, serveStart(&fakeLoginService{}, ""))

		// 名前と期限は、定数を使わずに書く。定数を使うと、定数を書き間違えても、一緒に間違って通ってしまう
		if c.Name != "__Host-login-start" {
			t.Errorf("Name = %q, want %q", c.Name, "__Host-login-start")
		}
		if c.MaxAge != 600 {
			t.Errorf("MaxAge = %d, want 600", c.MaxAge)
		}
		if !c.HttpOnly {
			t.Error("HttpOnly が付いていない")
		}
		if c.SameSite != http.SameSiteLaxMode {
			t.Errorf("SameSite = %v, want Lax", c.SameSite)
		}

		// この3つが合わないと、ブラウザは __Host- で始まる Cookie を黙って捨てる
		if !c.Secure {
			t.Error("Secure が付いていない")
		}
		if c.Path != "/" {
			t.Errorf("Path = %q, want %q", c.Path, "/")
		}
		if c.Domain != "" {
			t.Errorf("Domain = %q, want 空", c.Domain)
		}
	})

	// 値が違うと、戻ってきたときに合わず、だれもログインできない
	t.Run("GitHub に渡したものと同じ合言葉と PKCE の文字列を、Cookie に入れる", func(t *testing.T) {
		fake := &fakeLoginService{}
		v := loginStartValues(t, serveStart(fake, ""))

		if fake.gotState == "" || fake.gotVerifier == "" {
			t.Fatalf("state = %q, verifier = %q, want どちらも空でない", fake.gotState, fake.gotVerifier)
		}
		if got := v.Get("state"); got != fake.gotState {
			t.Errorf("state = %q, want %q", got, fake.gotState)
		}
		if got := v.Get("verifier"); got != fake.gotVerifier {
			t.Errorf("verifier = %q, want %q", got, fake.gotVerifier)
		}
	})

	t.Run("合言葉と PKCE の文字列は、押すたびに変わる", func(t *testing.T) {
		first, second := &fakeLoginService{}, &fakeLoginService{}
		serveStart(first, "")
		serveStart(second, "")

		if first.gotState == second.gotState {
			t.Errorf("state が2回とも %q", first.gotState)
		}
		if first.gotVerifier == second.gotVerifier {
			t.Errorf("verifier が2回とも %q", first.gotVerifier)
		}
	})

	t.Run("戻り先を、Cookie に入れる", func(t *testing.T) {
		// & と ; と空白は、そのまま Cookie に入れると、途中で切れたり消えたりする
		for _, want := range []string{"/articles/123", "/?q=a b&genre=go;x", ""} {
			v := loginStartValues(t, serveStart(&fakeLoginService{}, "?return_to="+url.QueryEscape(want)))

			if got := v.Get("return_to"); got != want {
				t.Errorf("return_to = %q, want %q", got, want)
			}
		}
	})
}

// 7 戻り先がよそのサイトなら、そこへは行かず、記事の一覧に戻る。
func TestSafeReturnTo(t *testing.T) {
	tests := []struct {
		name     string
		returnTo string
		want     string
	}{
		{"記事のページ", "/articles/123", "/articles/123"},
		{"記事の一覧", "/", "/"},
		{"? から後ろも、そのまま残す", "/articles/123?a=b&c=%20d", "/articles/123?a=b&c=%20d"},
		// 戻り先が分からないときも、一覧に戻る
		{"空", "", "/"},

		{"よそのサイト", "https://evil.example/", "/"},
		{"スクリプト", "javascript:alert(1)", "/"},
		{"/ で始まらない", "evil.example", "/"},

		// ブラウザは、/ が2つ以上続くと、その後ろをサイトの名前として読む
		{"/ が2つ", "//evil.example/", "/"},
		{"/ が3つ", "///evil.example/", "/"},
		{"/ が4つ", "////evil.example/", "/"},

		// ブラウザは、\ を / と同じに扱う
		{`/ のあとに \`, `/\evil.example/`, "/"},
		{`\ が2つ`, `\\evil.example/`, "/"},
		// http.Redirect が、/\evil.example/ に縮めて送る
		{`途中に \`, `/x/../\evil.example/`, "/"},

		// ブラウザは、タブと改行を取り除いてから読む
		{"/ のあとにタブ", "/\t/evil.example/", "/"},
		{"/ のあとに改行", "/\n/evil.example/", "/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := safeReturnTo(tt.returnTo); got != tt.want {
				t.Errorf("safeReturnTo(%q) = %q, want %q", tt.returnTo, got, tt.want)
			}
		})
	}
}

// serveCallback は、GET /login/callback を、本番と同じパターンで登録した mux に通す。
// query は、URL の ? から後ろ。start は、合言葉などを入れる Cookie の中身で、空なら Cookie を付けない。
func serveCallback(ls LoginService, ss SessionService, query, start string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login/callback", NewLoginHandler(ls, ss).Callback)

	req := httptest.NewRequest(http.MethodGet, "/login/callback"+query, nil)
	if start != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-login-start", Value: start})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// assertRedirect は、rec が want へ 302 で送っているかを確かめる。
func assertRedirect(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()

	if rec.Code != http.StatusFound {
		t.Errorf("Status code: %d, want 302", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

// 自分が始めたログインでなければ、続きに進まず断る。
func TestCallbackRejects(t *testing.T) {
	tests := []struct {
		name  string
		query string
		start string
		want  string
	}{
		// 24 使い終わった Cookie は消えているので、URL を開き直したときも、これと同じになる
		{"5、24 ボタンを押していないブラウザ", "?code=c&state=s", "", "/?login=failed"},
		{"5 Cookie の中身を読めない", "?code=c&state=s", "state=%zz", "/?login=failed"},

		{"6 合言葉が違う", "?code=c&state=other", "state=s&verifier=v&return_to=%2Farticles%2F123", "/articles/123?login=failed"},
		{"6 URL に合言葉がない", "?code=c", "state=s&verifier=v&return_to=%2Farticles%2F123", "/articles/123?login=failed"},
		// 空どうしを比べると、同じになってしまう
		{"6 URL にも Cookie にも合言葉がない", "?code=c", "verifier=v&return_to=%2Farticles%2F123", "/articles/123?login=failed"},
		{"6 戻り先に、もう ? が付いている", "?code=c&state=other", "state=s&verifier=v&return_to=%2F%3Fa%3Db", "/?a=b&login=failed"},

		{"7 戻り先がよそのサイト", "?code=c&state=other", "state=s&verifier=v&return_to=%2F%2Fevil.example%2F", "/?login=failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ls, ss := &fakeLoginService{}, &fakeSessionService{}
			assertRedirect(t, serveCallback(ls, ss, tt.query, tt.start), tt.want)

			// 送り先が合っていても、その前にログインさせていたら、断ったことにならない
			if ls.called || ss.called {
				t.Errorf("Login が呼ばれた = %t、Create が呼ばれた = %t, want どちらも false", ls.called, ss.called)
			}
		})
	}
}

// loginTestStart は、合言葉が s、戻り先が /articles/123 のときの、Cookie の中身。
const loginTestStart = "state=s&verifier=test-verifier&return_to=%2Farticles%2F123"

// captureLogs は、テストが終わるまで、ログの書き先を、返す Buffer に変える。
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &logs
}

// findCookie は、返事に付いた Cookie のうち、名前が name のものを返す。なければ nil を返す。
func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestCallback(t *testing.T) {
	t.Run("2 許可したら、ログインして、ボタンを押したページに戻る", func(t *testing.T) {
		ls := &fakeLoginService{userID: "user-1"}
		ss := &fakeSessionService{token: "test-session"}
		rec := serveCallback(ls, ss, "?code=test-code&state=s", loginTestStart)

		assertRedirect(t, rec, "/articles/123")

		// どれも string なので、渡す順や、取り出す名前を間違えてもビルドは通る
		if ls.gotCode != "test-code" {
			t.Errorf("code = %q, want %q", ls.gotCode, "test-code")
		}
		if ls.gotVerifier != "test-verifier" {
			t.Errorf("verifier = %q, want %q", ls.gotVerifier, "test-verifier")
		}
		if ss.gotUser != "user-1" {
			t.Errorf("渡された利用者の ID = %q, want %q", ss.gotUser, "user-1")
		}
	})

	t.Run("7 戻り先がよそのサイトなら、ログインして、記事の一覧に戻る", func(t *testing.T) {
		rec := serveCallback(&fakeLoginService{}, &fakeSessionService{token: "test-session"},
			"?code=test-code&state=s", "state=s&verifier=v&return_to=https%3A%2F%2Fevil.example%2F")

		assertRedirect(t, rec, "/")
	})

	t.Run("8、25 印は、守りの付いた Cookie で渡す", func(t *testing.T) {
		rec := serveCallback(&fakeLoginService{}, &fakeSessionService{token: "test-session"}, "?code=test-code&state=s", loginTestStart)

		c := findCookie(rec, "__Host-session")
		if c == nil {
			t.Fatal("__Host-session の Cookie がない")
		}
		if c.Value != "test-session" {
			t.Errorf("Value = %q, want %q", c.Value, "test-session")
		}
		if want := 34_560_000; c.MaxAge != want {
			t.Errorf("MaxAge = %d, want %d（400日）", c.MaxAge, want)
		}
		if !c.HttpOnly {
			t.Error("HttpOnly が付いていない")
		}
		if c.SameSite != http.SameSiteLaxMode {
			t.Errorf("SameSite = %v, want Lax", c.SameSite)
		}

		// この3つが合わないと、ブラウザは __Host- で始まる Cookie を黙って捨てる
		if !c.Secure {
			t.Error("Secure が付いていない")
		}
		if c.Path != "/" {
			t.Errorf("Path = %q, want %q", c.Path, "/")
		}
		if c.Domain != "" {
			t.Errorf("Domain = %q, want 空", c.Domain)
		}
	})

	// ログインしないで終わるもの。どれも、印を渡さない
	tests := []struct {
		name       string
		query      string
		loginErr   error
		sessionErr error
		want       string
	}{
		{"3 許可しなかった", "?error=access_denied&state=s", nil, nil, "/articles/123"},
		{"4 GitHub に聞いて失敗した", "?code=test-code&state=s", errors.New("GitHub が落ちた"), nil, "/articles/123?login=failed"},
		{"21 DB の失敗で、ログインの状態を作れない", "?code=test-code&state=s", nil, errors.New("DB が落ちた"), "/articles/123?login=failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 22 コードと印は、ログに残らない
			logs := captureLogs(t)

			ls := &fakeLoginService{userID: "user-1", err: tt.loginErr}
			ss := &fakeSessionService{token: "test-session", err: tt.sessionErr}
			rec := serveCallback(ls, ss, tt.query, loginTestStart)

			assertRedirect(t, rec, tt.want)

			if c := findCookie(rec, "__Host-session"); c != nil {
				t.Errorf("__Host-session の Cookie = %q, want なし", c.Value)
			}
			for _, secret := range []string{"test-code", "test-verifier", "test-session"} {
				if strings.Contains(logs.String(), secret) {
					t.Errorf("ログに %q が入っている: %s", secret, logs.String())
				}
			}
			// 画面には理由を出さないので、ログにないと、何が起きたか分からない
			failed := tt.loginErr != nil || tt.sessionErr != nil
			if logged := logs.Len() > 0; logged != failed {
				t.Errorf("ログに書いた = %t, want %t", logged, failed)
			}
		})
	}
}

func TestCallbackClearsStartCookie(t *testing.T) {
	t.Run("24 使い終わった Cookie を消す", func(t *testing.T) {
		c := loginStartCookie(t, serveCallback(&fakeLoginService{}, &fakeSessionService{}, "?code=c&state=other", "state=s&verifier=v&return_to=%2F"))

		if c.Name != "__Host-login-start" {
			t.Errorf("Name = %q, want %q", c.Name, "__Host-login-start")
		}
		if c.MaxAge >= 0 {
			t.Errorf("MaxAge = %d, want 負の数", c.MaxAge)
		}
		// この3つが合わないと、ブラウザは消す指示ごと無視して、元の Cookie を残す
		if !c.Secure {
			t.Error("Secure が付いていない")
		}
		if c.Path != "/" {
			t.Errorf("Path = %q, want %q", c.Path, "/")
		}
		if c.Domain != "" {
			t.Errorf("Domain = %q, want 空", c.Domain)
		}
	})
}

// serveLogout は、POST /logout を、本番と同じパターンで登録した mux に通す。
// token は、ブラウザが送ってくる印で、空なら Cookie を付けない。
func serveLogout(ss SessionService, token string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /logout", NewLoginHandler(&fakeLoginService{}, ss).Logout)

	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// もう無効な印で押したとき（17）も、Delete が nil を返すので、ここの成功と同じになる。
// Delete が nil を返すことは、internal/session のテストで確かめている。
func TestLogout(t *testing.T) {
	t.Run("15、16 送られてきた印を無効にして、ブラウザの Cookie も消す", func(t *testing.T) {
		ss := &fakeSessionService{}
		rec := serveLogout(ss, "test-session")

		if rec.Code != http.StatusNoContent {
			t.Errorf("Status code: %d, want 204", rec.Code)
		}
		if ss.gotToken != "test-session" {
			t.Errorf("渡された印 = %q, want %q", ss.gotToken, "test-session")
		}

		c := findCookie(rec, "__Host-session")
		if c == nil {
			t.Fatal("__Host-session を消す指示がない")
		}
		if c.MaxAge >= 0 {
			t.Errorf("MaxAge = %d, want 負の数", c.MaxAge)
		}
		// この3つが合わないと、ブラウザは消す指示ごと無視して、元の Cookie を残す
		if !c.Secure {
			t.Error("Secure が付いていない")
		}
		if c.Path != "/" {
			t.Errorf("Path = %q, want %q", c.Path, "/")
		}
		if c.Domain != "" {
			t.Errorf("Domain = %q, want 空", c.Domain)
		}
	})

	// よそのサイトからフォームを送られたときは、SameSite=Lax なので、印が付いてこない。
	// そこで消す指示を返すと、押していないのに、ログアウトした状態になる
	t.Run("17、20 印がなければ、エラーにせず、Cookie を消す指示も返さない", func(t *testing.T) {
		ss := &fakeSessionService{}
		rec := serveLogout(ss, "")

		if rec.Code != http.StatusNoContent {
			t.Errorf("Status code: %d, want 204", rec.Code)
		}
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("Set-Cookie = %q, want なし", got)
		}
		if ss.called {
			t.Error("Delete が呼ばれた")
		}
	})

	// DB の印はまだ使える。Cookie だけ消すと、もう一度押して無効にすることができなくなる
	t.Run("DB の失敗なら、500 を返し、Cookie は消さない", func(t *testing.T) {
		logs := captureLogs(t)
		rec := serveLogout(&fakeSessionService{err: errors.New("DB が落ちた")}, "test-session")

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("Status code: %d, want 500", rec.Code)
		}
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("Set-Cookie = %q, want なし", got)
		}
		if !strings.Contains(logs.String(), "DB が落ちた") {
			t.Errorf("ログに原因がない: %q", logs.String())
		}
		if strings.Contains(logs.String(), "test-session") {
			t.Errorf("ログに印が入っている: %s", logs.String())
		}
	})
}

// serveLoginRoutes は、RegisterRoutes で全部の入り口を登録した mux に、印を付けた要求を1つ通す。
// 書き込む入り口は閉じておく。閉じていても、ログインとログアウトは動く。
func serveLoginRoutes(ss SessionService, method, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewArticleHandler(&fakeArticleService{}, &fakeQuestionService{}), NewAnswerHandler(&fakeAnswerService{}),
		NewLoginHandler(&fakeLoginService{}, ss), false)

	req := httptest.NewRequest(method, path, nil)
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "test-session"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestRegisterRoutesLogin(t *testing.T) {
	// 中の動きは、それぞれの入り口のテストで確かめている。ここでは、決めた URL につながっていることだけを見る
	t.Run("GET /login は、GitHub の画面へ送る", func(t *testing.T) {
		assertRedirect(t, serveLoginRoutes(&fakeSessionService{}, http.MethodGet, "/login"), loginTestAuthURL)
	})

	t.Run("GET /login/callback は、ボタンを押していなければ断る", func(t *testing.T) {
		assertRedirect(t, serveLoginRoutes(&fakeSessionService{}, http.MethodGet, "/login/callback"), "/?login=failed")
	})

	t.Run("POST /logout は、印を無効にする", func(t *testing.T) {
		ss := &fakeSessionService{}
		rec := serveLoginRoutes(ss, http.MethodPost, "/logout")

		if rec.Code != http.StatusNoContent {
			t.Errorf("Status code: %d, want 204", rec.Code)
		}
		if ss.gotToken != "test-session" {
			t.Errorf("渡された印 = %q, want %q", ss.gotToken, "test-session")
		}
	})

	// リンクを踏んだときは GET になり、SameSite=Lax でも印が付いてくる。なので、GET で受けないことで防ぐ
	t.Run("18 よそのサイトのリンクを踏んだだけでは、ログアウトしない", func(t *testing.T) {
		ss := &fakeSessionService{}
		rec := serveLoginRoutes(ss, http.MethodGet, "/logout")

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("Status code: %d, want 405", rec.Code)
		}
		if ss.called {
			t.Error("Delete が呼ばれた")
		}
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("Set-Cookie = %q, want なし", got)
		}
	})
}
