package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// テストケースの一覧は Issue #58 の12月28日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。

// 登録で送る本文。閉じているから断られたのか、本文がおかしいから断られたのかを見分けるため、正しいものを送る。
const routesTestRegisterBody = `{"url": "https://example.com/article"}`

// serveRoutes は、RegisterRoutes で全部の入り口を登録した mux に、ログインした人の要求を1つ通す。
// 入り口を閉じるのは RegisterRoutes で、ハンドラ（Register や Finish）は、閉じているかどうかを知らない。
// ハンドラを直接呼ぶと、閉じていても動いてしまうので、必ず mux を通す。
func serveRoutes(articles *fakeArticleService, answers *fakeAnswerService, open bool, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewArticleHandler(articles, &fakeQuestionService{}), NewAnswerHandler(answers), NewLoginHandler(&fakeLoginService{}, &fakeSessionService{userID: testUserID}), open)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	addSessionCookie(req, "test-session")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// 閉じているときに、書き込む入り口だけが断ることを確かめる。
func TestRegisterRoutesClosed(t *testing.T) {
	t.Run("1 記事を登録すると、403 と理由が返り、登録の処理は呼ばれない", func(t *testing.T) {
		articles := &fakeArticleService{}
		rec := serveRoutes(articles, &fakeAnswerService{}, false, http.MethodPost, "/articles", routesTestRegisterBody)

		assertErrorResponse(t, rec, http.StatusForbidden, "writes_closed", "このサーバーでは、記事の登録と答えの記録を受け付けていません。")

		if articles.called {
			t.Error("閉じているのに、登録の処理が呼ばれた")
		}
	})

	t.Run("2 「終える」を送ると、403 と理由が返り、記録の処理は呼ばれない", func(t *testing.T) {
		answers := &fakeAnswerService{}
		rec := serveRoutes(&fakeArticleService{}, answers, false, http.MethodPost, "/articles/"+getTestArticleID+"/answers", finishTestBody)

		assertErrorResponse(t, rec, http.StatusForbidden, "writes_closed", "このサーバーでは、記事の登録と答えの記録を受け付けていません。")

		if answers.called {
			t.Error("閉じているのに、記録の処理が呼ばれた")
		}
	})

	// 読む入り口は、送る先が違うだけなので、まとめて回す
	reads := []struct {
		name string
		path string
	}{
		{"3 記事と問いは、今までどおり見られる", "/articles/" + getTestArticleID},
		{"4 要点は、今までどおり見られる", "/articles/" + getTestArticleID + "/key-points"},
		{"5 読み終えた記録を見る入り口も、今までどおり動く", "/articles/" + getTestArticleID + "/answers"},
		// これだけは、あとから足した入り口なので、Issue #58 の12月29日のコメントの一覧の番号
		{"12月29日の6 記事の一覧は、見られる", "/articles"},
	}
	for _, tt := range reads {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveRoutes(&fakeArticleService{}, &fakeAnswerService{}, false, http.MethodGet, tt.path, "")

			// 返る中身は、それぞれの入り口のテストで確かめている
			if rec.Code != http.StatusOK {
				t.Errorf("Status code: %d, want 200", rec.Code)
			}
		})
	}
}

// 開いているときに、書き込む入り口が今までどおり動くことを確かめる。
func TestRegisterRoutesOpen(t *testing.T) {
	t.Run("6 登録が、今までどおり動く", func(t *testing.T) {
		articles := &fakeArticleService{}
		rec := serveRoutes(articles, &fakeAnswerService{}, true, http.MethodPost, "/articles", routesTestRegisterBody)

		if rec.Code != http.StatusOK {
			t.Errorf("Status code: %d, want 200", rec.Code)
		}
		if !articles.called {
			t.Error("開いているのに、登録の処理が呼ばれていない")
		}
	})

	t.Run("6 「終える」が、今までどおり動く", func(t *testing.T) {
		answers := &fakeAnswerService{}
		rec := serveRoutes(&fakeArticleService{}, answers, true, http.MethodPost, "/articles/"+getTestArticleID+"/answers", finishTestBody)

		if rec.Code != http.StatusNoContent {
			t.Errorf("Status code: %d, want 204", rec.Code)
		}
		if !answers.called {
			t.Error("開いているのに、記録の処理が呼ばれていない")
		}
	})
}
