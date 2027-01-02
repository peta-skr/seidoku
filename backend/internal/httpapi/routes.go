package httpapi

import (
	"net/http"
)

// RegisterRoutes は、記事、答え、ログインの入り口を mux に登録する。
// open が false のときは、書き込む2つの入り口（記事の登録と、答えの記録）を閉じ、403 を返す。
// 読む入り口と、ログインとログアウトの入り口は、いつも開いている。
//
// 書き込む入り口と、自分の答えを読む入り口は、requireLogin を通して、ログインした人だけに開く。
// 画面でボタンを隠しても、サーバーに直接送られることがあるので、断るのはここでする。
// main に置かず関数に分けているのは、本番と同じ登録のまま、テストから呼べるようにするため。
func RegisterRoutes(mux *http.ServeMux, articleHandler *ArticleHandler, answerHandler *AnswerHandler, loginHandler *LoginHandler, open bool) {

	register := loginHandler.requireLogin(articleHandler.Register)
	finish := loginHandler.requireLogin(answerHandler.Finish)
	if !open {
		register = rejectWrite
		finish = rejectWrite
	}
	mux.HandleFunc("POST /articles", register)
	mux.HandleFunc("GET /articles", articleHandler.List)
	mux.HandleFunc("GET /articles/{id}", articleHandler.Get)
	mux.HandleFunc("GET /articles/{id}/key-points", articleHandler.KeyPoints)

	mux.HandleFunc("POST /articles/{id}/answers", finish)
	mux.HandleFunc("GET /articles/{id}/answers", loginHandler.requireLogin(answerHandler.Get))

	mux.HandleFunc("GET /me", loginHandler.Me)
	mux.HandleFunc("GET /login", loginHandler.Start)
	mux.HandleFunc("GET /login/callback", loginHandler.Callback)
	// GET では受けない。リンクを踏んだだけで、ログアウトしてしまうため
	mux.HandleFunc("POST /logout", loginHandler.Logout)
}

// rejectWrite は、書き込みを閉じていることを 403 で返す。閉じている入り口に、本来の処理の代わりに登録する。
func rejectWrite(w http.ResponseWriter, r *http.Request) {
	writeError(w, apiErrWritesClosed)
}
