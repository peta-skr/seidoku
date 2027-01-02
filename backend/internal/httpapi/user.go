package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/peta-skr/seidoku/backend/internal/session"
)

// apiErrNotLoggedIn は、ログインしていないと使えない入り口に、ログインしないで来たときの応答（401）。
// 期限が切れた印でも、でたらめな印でも、印がなくても、これになる。分けて返すと、その印が前は本物だったことを教えてしまうため。
var apiErrNotLoggedIn = apiError{http.StatusUnauthorized, "not_logged_in", "ログインが切れました。もう一度ログインしてください。"}

// userIDKey は、リクエストの context に、利用者の ID を入れるときのキー。
// 専用の型にするのは、ほかのパッケージが入れた値と、キーがぶつからないようにするため。
type userIDKey struct{}

// requireLogin は、ログインしている人だけを next に通す入り口を返す。
// ログインしていなければ 401、確かめるときに DB が失敗したら 500 を返し、next は呼ばない。
// next の中では、currentUserID で利用者の ID を取れる。
func (h *LoginHandler) requireLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := h.authenticate(r)
		if errors.Is(err, session.ErrSessionNotFound) {
			writeError(w, apiErrNotLoggedIn)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "ログインしているかを確かめられなかった", "error", err)
			writeError(w, apiErrInternal)
			return
		}

		// その人だけに見せる返事なので、途中のサーバーやブラウザに残させない
		w.Header().Set("Cache-Control", "no-store")
		next(w, r.WithContext(context.WithValue(r.Context(), userIDKey{}, userID)))
	}
}

// authenticate は、r に付いている印から、ログインしている利用者の ID を返す。
// 印がないとき、もう使えないときは session.ErrSessionNotFound を返す。
func (h *LoginHandler) authenticate(r *http.Request) (string, error) {
	c, err := r.Cookie(loginTokenCookieName)
	if err != nil {
		return "", session.ErrSessionNotFound
	}
	return h.session.Authenticate(r.Context(), c.Value)
}

// currentUserID は、r を送ってきた利用者の ID を返す。requireLogin を通した入り口の中でだけ使う。
// 通し忘れた入り口では空文字になり、答えの Service も、LLM を呼ぶ回数を数える係も、UUID として読めずに断る。
// なので、ほかの人の記録には触れず、数えないまま LLM を呼ぶこともない。
func currentUserID(r *http.Request) string {
	userID, _ := r.Context().Value(userIDKey{}).(string)
	return userID
}

// meResponse は、GET /me が返す JSON。ログインしていなければ、user_id が null になる。
type meResponse struct {
	UserID *string `json:"user_id"`
}

// Me は GET /me の入り口。今ログインしている利用者の ID を返す。画面は、これを見て、出すボタンを決める。
//
// ログインしていないときも、401 ではなく 200 で返す。ログインしないで見ているのは、失敗ではないため。
// DB の失敗は 500 で返す。同じにすると、DB が少し止まっただけで、全員がログアウトしたように見える。
func (h *LoginHandler) Me(w http.ResponseWriter, r *http.Request) {
	// ログインしていなければ、user_id は null のまま返す
	var res meResponse

	userID, err := h.authenticate(r)
	switch {
	case err == nil:
		res.UserID = &userID
	case !errors.Is(err, session.ErrSessionNotFound):
		slog.ErrorContext(r.Context(), "ログインしているかを確かめられなかった", "error", err)
		writeError(w, apiErrInternal)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}
