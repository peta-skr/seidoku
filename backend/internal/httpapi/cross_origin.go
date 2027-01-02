package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
)

// apiErrCrossOrigin は、よそのサイトから送られてきた要求への応答（403）。
var apiErrCrossOrigin = apiError{http.StatusForbidden, "cross_origin", "このサイトの外から送られた操作は、受け付けていません。"}

// ProtectCrossOrigin は、よそのサイトから送られた要求を 403 で断ってから、next に渡すハンドラを返す。
// GET のように読むだけの要求と、ブラウザ以外（curl など）からの要求は、そのまま通す。
//
// 印の Cookie には SameSite=Lax も付いているので、守りは2枚になる。片方を間違えても、もう片方で止まる。
//
// publicOrigin は、利用者がブラウザで開くサイト（https://example.com の形）。ここからの要求は通す。
// 間に Next.js が入ると、Go に届く Host が変わる。教えておかないと、Sec-Fetch-Site を送らない古いブラウザでは、自分の画面からの要求まで断ってしまう。
func ProtectCrossOrigin(next http.Handler, publicOrigin string) (http.Handler, error) {
	protection := http.NewCrossOriginProtection()
	if err := protection.AddTrustedOrigin(publicOrigin); err != nil {
		return nil, fmt.Errorf("protect cross origin: %w", err)
	}
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.InfoContext(r.Context(), "よそのサイトからの要求を断った", "method", r.Method, "path", r.URL.Path)
		writeError(w, apiErrCrossOrigin)
	}))
	return protection.Handler(next), nil
}
