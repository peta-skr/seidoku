package httpapi

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
)

const (
	// loginStartCookieName は、合言葉などを入れる Cookie の名前。
	// __Host- で始めると、Secure で、Path が / で、Domain がないときだけ、ブラウザが受け取る。条件に合わないと、黙って捨てられる
	loginStartCookieName = "__Host-login-start"

	// loginStartMaxAgeSeconds は、合言葉などを入れる Cookie の期限（10分）。GitHub のコードが切れるまでの長さに合わせてある
	loginStartMaxAgeSeconds = 10 * 60

	// loginTokenCookieName は、ログインの印を入れる Cookie の名前。__Host- で始める理由は、loginStartCookieName と同じ
	loginTokenCookieName = "__Host-session"

	// loginTokenMaxAgeSeconds は、ログインの印を入れる Cookie の期限（400日）。Chrome が認める、いちばん長い期限。
	// ログインが切れたかは、DB の期限だけで決める。短くすると、使い続けている人のログインが、DB より先に切れてしまう
	loginTokenMaxAgeSeconds = 400 * 24 * 60 * 60
)

// LoginService は、LoginHandler が使うログインの処理。本物は *login.Service。
// interface で受け取る理由は、ArticleService と同じ。
type LoginService interface {
	AuthURL(state, verifier string) string
	Login(ctx context.Context, code, verifier string) (string, error)
}

// SessionService は、LoginHandler が使うログインの状態の処理。本物は *session.Service。
// interface で受け取る理由は、ArticleService と同じ。
type SessionService interface {
	Create(ctx context.Context, userID string) (string, error)
	Authenticate(ctx context.Context, token string) (string, error)
	Delete(ctx context.Context, token string) error
}

// LoginHandler は、ログインについての入り口をまとめる。
type LoginHandler struct {
	service LoginService
	session SessionService
}

// NewLoginHandler は、ls と ss を使う LoginHandler を返す。
func NewLoginHandler(ls LoginService, ss SessionService) *LoginHandler {
	return &LoginHandler{
		service: ls,
		session: ss,
	}
}

// Start は GET /login の入り口。ログインのボタンを押した人を、302 で GitHub の画面へ送る。
//
// 戻ってきたときに同じブラウザかを確かめられるように、合言葉、PKCE の文字列、戻り先（return_to）を、1つの Cookie に入れて渡す。
// 戻り先がよそのサイトかは、ここでは確かめない。Cookie の中身は書き換えられるので、使う直前に確かめる。
func (h *LoginHandler) Start(w http.ResponseWriter, r *http.Request) {
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()

	authURL := h.service.AuthURL(state, verifier)
	v := url.Values{}
	v.Set("state", state)
	v.Set("verifier", verifier)
	v.Set("return_to", r.URL.Query().Get("return_to"))

	http.SetCookie(w, &http.Cookie{
		Name:     loginStartCookieName,
		MaxAge:   loginStartMaxAgeSeconds,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Value:    v.Encode(),
	})

	http.Redirect(w, r, authURL, http.StatusFound)
}

// Callback は GET /login/callback の入り口。GitHub から戻ってきた人をログインさせて、302 でボタンを押したページに戻す。
//
// Cookie の合言葉と、URL の合言葉（state）が違えば、自分が始めたログインではないので断る。
// 断ったときと失敗したときは、戻す URL に login=failed を付ける。理由は画面に伝えず、GitHub と DB の失敗だけをログに書く。
// GitHub の画面で許可しなかった人は、自分でやめたと分かっているので、何も付けずに戻す。
func (h *LoginHandler) Callback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(loginStartCookieName)
	if err != nil {
		http.Redirect(w, r, "/?login=failed", http.StatusFound)
		return
	}

	v, err := url.ParseQuery(c.Value)
	if err != nil {
		http.Redirect(w, r, "/?login=failed", http.StatusFound)
		return
	}

	// 使い終わった Cookie を消す
	http.SetCookie(w, &http.Cookie{
		Name:     loginStartCookieName,
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	returnURL := safeReturnTo(v.Get("return_to"))

	urlState := r.URL.Query().Get("state")
	cookieState := v.Get("state")

	if urlState != cookieState || urlState == "" || cookieState == "" {
		http.Redirect(w, r, withLoginFailed(returnURL), http.StatusFound)
		return
	}

	if r.URL.Query().Get("error") == "access_denied" {
		http.Redirect(w, r, returnURL, http.StatusFound)
		return
	}

	userID, err := h.service.Login(r.Context(), r.URL.Query().Get("code"), v.Get("verifier"))
	if err != nil {
		slog.ErrorContext(r.Context(), "ログインに失敗した", "error", err)
		http.Redirect(w, r, withLoginFailed(returnURL), http.StatusFound)
		return
	}

	token, err := h.session.Create(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "ログインの状態を作れなかった", "error", err)
		http.Redirect(w, r, withLoginFailed(returnURL), http.StatusFound)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     loginTokenCookieName,
		Value:    token,
		MaxAge:   loginTokenMaxAgeSeconds,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, returnURL, http.StatusFound)
}

// Logout は POST /logout の入り口。送られてきた印を使えなくして、ブラウザの Cookie も消す。成功したら、本文なしの 204 を返す。
// もう無効な印や、印がないときも 204 を返す。どの場合も、ログアウトした状態になっているため。
//
// 印がないときは、Cookie を消す指示を返さない。よそのサイトからフォームを送られたときは、印が付いてこない。
// そこで消すと、押していないのにログアウトした状態になってしまう。
func (h *LoginHandler) Logout(w http.ResponseWriter, r *http.Request) {
	token, err := r.Cookie(loginTokenCookieName)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	err = h.session.Delete(r.Context(), token.Value)
	if err != nil {
		slog.ErrorContext(r.Context(), "ログアウトに失敗した", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     loginTokenCookieName,
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	w.WriteHeader(http.StatusNoContent)
}

// safeReturnTo は、returnTo が seidoku の中の場所なら、そのまま返す。よそのサイトや、読めないものなら、記事の一覧（/）を返す。
//
// 確かめるのは、組み立て直した u.String() ではなく、実際に返す returnTo。u.String() では、\ が %5C に変わっていて見つからない。
func safeReturnTo(returnTo string) string {
	u, err := url.Parse(returnTo)
	if err != nil {
		return "/"
	}

	if u.Scheme != "" || u.Host != "" {
		return "/"
	}

	// / が3つ以上続くと、Go は Host を空と読むが、ブラウザはよそのサイトとして読む
	if !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") {
		return "/"
	}

	// ブラウザは、\ を / と同じに扱う
	if strings.Contains(returnTo, "\\") {
		return "/"
	}

	return returnTo
}

// withLoginFailed は、ログインに失敗したことを画面に伝えるために、returnURL に login=failed を付けて返す。
// 前から付いている ? の後ろは、残す。
func withLoginFailed(returnURL string) string {
	u, err := url.Parse(returnURL)
	if err != nil {
		return "/?login=failed"
	}

	q := u.Query()
	q.Set("login", "failed")
	u.RawQuery = q.Encode()

	return u.String()
}
