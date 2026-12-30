package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/article"
)

// テストケースの一覧は Issue #58 の12月29日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。
// どの記事を、どの順で出すか（1〜4）は、DB を使う internal/article のテストで確かめる。ここでは、応答の形を見る。
// 書き込みを閉じたサーバーでも見られること（6）は、routes_test.go で確かめる。

// serveList は、GET /articles を、本番と同じパターンで登録した mux に通す。
// 一覧は問いの処理（QuestionService）を使わないので、nil を渡す。
func serveList(service *fakeArticleService) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /articles", NewArticleHandler(service, nil).List)

	req := httptest.NewRequest(http.MethodGet, "/articles", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// List が、記事の一覧を、決めた形の応答に直すことを確かめる。
func TestList(t *testing.T) {

	t.Run("1 記事を、渡された順に、ID、題、元の記事の URL、問いの数、ジャンルつきで返す", func(t *testing.T) {
		items := []article.ListItem{
			{
				ID:    "0193b3c4-0000-7000-8000-000000000002",
				Title: "チャネルの閉じ方",
				// 整える前の形（www. あり、末尾の / あり）のまま返ることを見る
				SourceURL:     "https://www.example.com/articles/close-channel/",
				QuestionCount: 2,
				// ジャンルがまだ付いていない記事。応答では null になることを見る
				Genre: "",
			},
			{
				ID:            "0193b3c4-0000-7000-8000-000000000001",
				Title:         "Go の context を読む",
				SourceURL:     "https://example.com/articles/go-context",
				QuestionCount: 3,
				Genre:         "Go",
			},
		}

		rec := serveList(&fakeArticleService{items: items})
		got := decodeGetResponse(t, rec)

		// 丸ごと比べるので、決めたもの以外のキーが紛れ込んだときも、ここで分かる。
		// JSON の数は、map に読むと float64 になる
		want := map[string]any{
			"articles": []any{
				map[string]any{
					"id":             "0193b3c4-0000-7000-8000-000000000002",
					"title":          "チャネルの閉じ方",
					"source_url":     "https://www.example.com/articles/close-channel/",
					"question_count": float64(2),
					"genre":          nil,
				},
				map[string]any{
					"id":             "0193b3c4-0000-7000-8000-000000000001",
					"title":          "Go の context を読む",
					"source_url":     "https://example.com/articles/go-context",
					"question_count": float64(3),
					"genre":          "Go",
				},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("応答 = %v, want %v", got, want)
		}
	})

	t.Run("4 出せる記事が1つもないと、200 で、空の一覧を返す", func(t *testing.T) {
		// 本物の Service は、記事がないと空の配列を返す。nil でも [] になることを見るため、ここでは nil を返す
		rec := serveList(&fakeArticleService{items: nil})
		got := decodeGetResponse(t, rec)

		want := map[string]any{"articles": []any{}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("応答 = %v, want %v（null ではなく、空の配列）", got, want)
		}
	})

	t.Run("5 一覧を引くところで知らないエラーが起きたら 500", func(t *testing.T) {
		rec := serveList(&fakeArticleService{err: errors.New("db is down")})

		assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
	})
}
