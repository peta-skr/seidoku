package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/question"
)

// keyPointsTestData は、偽物が返す要点と根拠。文は自作。
// 1つ目の問いの引用は、要点を2つ支えている。2つ目の問いの引用は、見出しがない。
var keyPointsTestData = []question.QuestionKeyPoints{
	{
		QuestionID: "0193b3c4-8000-7000-8000-000000000001",
		KeyPoints: []question.KeyPoint{
			{
				Body: "止める合図を伝える",
				Evidence: []question.EvidenceQuote{
					{Quote: "context は、止める合図と期限を伝えます。", Heading: "context とは"},
				},
			},
			{
				Body: "期限を伝える",
				Evidence: []question.EvidenceQuote{
					{Quote: "context は、止める合図と期限を伝えます。", Heading: "context とは"},
					{Quote: "期限が来ると、Done が閉じます。", Heading: "期限"},
				},
			},
		},
	},
	{
		QuestionID: "0193b3c4-8000-7000-8000-000000000002",
		KeyPoints: []question.KeyPoint{
			{
				Body: "タイマーが残る",
				Evidence: []question.EvidenceQuote{
					{Quote: "cancel を呼ばないと、期限までタイマーが残ります。", Heading: ""},
				},
			},
		},
	},
}

// serveKeyPoints は、GET /articles/{id}/key-points を、本番と同じパターンで登録した mux に通す（serveGet と同じ理由）。
func serveKeyPoints(h *ArticleHandler, id string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /articles/{id}/key-points", h.KeyPoints)

	req := httptest.NewRequest(http.MethodGet, "/articles/"+id+"/key-points", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// KeyPoints が、要点と根拠を、決めた形の応答に直すことを確かめる。
// テストケースの一覧は Issue #28 の12月22日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。
// 並べる順（2、12）と、ほかの記事が混ざらないこと（3）は、DB から読むところ（internal/question）のテストで確かめる。
func TestKeyPoints(t *testing.T) {

	t.Run("1, 9, 10, 11 問いごとに、要点と、その中の引用を返す", func(t *testing.T) {
		fakeArticle := &fakeArticleService{
			article: article.Article{ID: getTestArticleID, Title: "Go の context を読む"},
		}
		fakeQuestions := &fakeQuestionService{keyPoints: keyPointsTestData}

		rec := serveKeyPoints(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)
		got := decodeGetResponse(t, rec)

		if fakeArticle.gotID != getTestArticleID {
			t.Errorf("Get に渡された ID = %q, want %q", fakeArticle.gotID, getTestArticleID)
		}
		if fakeQuestions.gotID != getTestArticleID {
			t.Errorf("ListKeyPointsByArticle に渡された ID = %q, want %q", fakeQuestions.gotID, getTestArticleID)
		}

		// 応答の全体を比べる。余分なキーが増えたときも、ここで落ちる
		assertJSONEqual(t, got, `{
			"questions": [
				{
					"id": "0193b3c4-8000-7000-8000-000000000001",
					"key_points": [
						{
							"body": "止める合図を伝える",
							"evidence": [
								{"quote": "context は、止める合図と期限を伝えます。", "heading": "context とは"}
							]
						},
						{
							"body": "期限を伝える",
							"evidence": [
								{"quote": "context は、止める合図と期限を伝えます。", "heading": "context とは"},
								{"quote": "期限が来ると、Done が閉じます。", "heading": "期限"}
							]
						}
					]
				},
				{
					"id": "0193b3c4-8000-7000-8000-000000000002",
					"key_points": [
						{
							"body": "タイマーが残る",
							"evidence": [
								{"quote": "cancel を呼ばないと、期限までタイマーが残ります。", "heading": ""}
							]
						}
					]
				}
			]
		}`)
	})

	// 問いがない理由は、この応答では分からない（GET /articles/{id} で分かる）。どちらも同じ応答になる
	generatedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	emptyTests := []struct {
		name      string
		article   article.Article
		keyPoints []question.QuestionKeyPoints
	}{
		{
			name:    "4 まだ問いを作っていない記事は、200 で、空の一覧を返す",
			article: article.Article{ID: getTestArticleID, Title: "Go の context を読む"},
			// 本物の Reader は空の配列を返す。nil でも [] になることを見るため、ここでは nil を返す
			keyPoints: nil,
		},
		{
			name: "5 問いを作れなかった記事は、200 で、空の一覧を返す",
			article: article.Article{
				ID:                     getTestArticleID,
				Title:                  "短いメモ",
				QuestionsGeneratedAt:   &generatedAt,
				QuestionsFailureReason: "根拠のある問いが2問に満たなかった",
			},
			keyPoints: []question.QuestionKeyPoints{},
		},
	}
	for _, tt := range emptyTests {
		t.Run(tt.name, func(t *testing.T) {
			fakeArticle := &fakeArticleService{article: tt.article}
			fakeQuestions := &fakeQuestionService{keyPoints: tt.keyPoints}

			rec := serveKeyPoints(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)
			got := decodeGetResponse(t, rec)

			assertJSONEqual(t, got, `{"questions": []}`)
		})
	}

	notFoundTests := []struct {
		name string
		id   string
	}{
		{name: "6 記事の ID が DB にないときは 404", id: "0193b3c4-ffff-7fff-bfff-ffffffffffff"},
		{name: "7 ID が UUID として読めないときは 404", id: "not-a-uuid"},
	}
	for _, tt := range notFoundTests {
		t.Run(tt.name, func(t *testing.T) {
			fakeArticle := &fakeArticleService{
				err: fmt.Errorf("%w: %s", article.ErrNotFound, tt.id),
			}
			fakeQuestions := &fakeQuestionService{keyPoints: keyPointsTestData}

			rec := serveKeyPoints(NewArticleHandler(fakeArticle, fakeQuestions), tt.id)

			if fakeArticle.gotID != tt.id {
				t.Errorf("Get に渡された ID = %q, want %q", fakeArticle.gotID, tt.id)
			}
			// 記事がないのに、要点を引きにいかない
			if fakeQuestions.called {
				t.Errorf("ListKeyPointsByArticle が呼ばれた")
			}

			assertErrorResponse(t, rec, http.StatusNotFound, "article_not_found", apiErrArticleNotFound.message)
		})
	}

	t.Run("8 記事を引くところで知らないエラーが起きたら 500", func(t *testing.T) {
		fakeArticle := &fakeArticleService{err: errors.New("db is down")}
		fakeQuestions := &fakeQuestionService{keyPoints: keyPointsTestData}

		rec := serveKeyPoints(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)

		if fakeQuestions.called {
			t.Errorf("ListKeyPointsByArticle が呼ばれた")
		}

		assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
	})

	t.Run("8 要点を引くところで知らないエラーが起きたら 500", func(t *testing.T) {
		fakeArticle := &fakeArticleService{
			article: article.Article{ID: getTestArticleID, Title: "Go の context を読む"},
		}
		fakeQuestions := &fakeQuestionService{err: errors.New("db is down")}

		rec := serveKeyPoints(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)

		// 空の一覧を 200 で返さない。問いがない記事と、見分けられなくなるため
		assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
	})
}

// assertJSONEqual は、読み戻した応答 got が、want の JSON と同じ中身かを確かめる。キーの順番と空白の違いは見ない。
func assertJSONEqual(t *testing.T, got map[string]any, want string) {
	t.Helper()

	var wantMap map[string]any
	if err := json.Unmarshal([]byte(want), &wantMap); err != nil {
		t.Fatalf("want を JSON として読めない: %v", err)
	}
	if !reflect.DeepEqual(got, wantMap) {
		t.Errorf("応答:\n got %v\nwant %v", got, wantMap)
	}
}
