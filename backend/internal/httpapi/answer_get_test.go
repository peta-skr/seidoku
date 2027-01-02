package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/answer"
)

// serveGetAnswers は、GET /articles/{id}/answers を、本番と同じパターンで登録した mux に通す（serveGet と同じ理由）。
func serveGetAnswers(s AnswerService, articleID string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /articles/{id}/answers", asTestUser(NewAnswerHandler(s).Get))

	req := httptest.NewRequest(http.MethodGet, "/articles/"+articleID+"/answers", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// 書いた答えの記録を、決めた形の応答に直すことを確かめる。
// テストケースの一覧は Issue #30 の12月27日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。
// 並べる順（1）と、ほかの利用者や記事の答えが混ざらないこと（3、4）は、DB から読むところ（internal/answer）のテストで確かめる。
func TestGetAnswers(t *testing.T) {
	t.Run("6 読み終えた記事では、日時と答えを返す", func(t *testing.T) {
		finishedAt := time.Date(2026, 12, 27, 3, 4, 5, 0, time.UTC)
		fake := &fakeAnswerService{record: answer.Record{
			FinishedAt: &finishedAt,
			Answers: []answer.Answer{
				{QuestionID: "0193b3c4-8000-7000-8000-000000000001", Text: "止める合図と期限"},
				{QuestionID: "0193b3c4-8000-7000-8000-000000000002", GaveUp: true},
			},
		}}

		got := decodeGetResponse(t, serveGetAnswers(fake, getTestArticleID))

		if fake.gotUser != testUserID {
			t.Errorf("渡された利用者の ID = %q, want %q", fake.gotUser, testUserID)
		}
		if fake.gotArticle != getTestArticleID {
			t.Errorf("渡された記事の ID = %q, want %q", fake.gotArticle, getTestArticleID)
		}
		// 応答の全体を比べる。余分なキーが増えたときも、ここで落ちる
		assertJSONEqual(t, got, `{
			"finished_at": "2026-12-27T03:04:05Z",
			"answers": [
				{"question_id": "0193b3c4-8000-7000-8000-000000000001", "answer": "止める合図と期限", "gave_up": false},
				{"question_id": "0193b3c4-8000-7000-8000-000000000002", "answer": "", "gave_up": true}
			]
		}`)
	})

	t.Run("7 まだ読み終えていない記事では、日時が null、答えが [] になる", func(t *testing.T) {
		// Answers は nil のまま渡す。それでも null にならないことを確かめる
		got := decodeGetResponse(t, serveGetAnswers(&fakeAnswerService{}, getTestArticleID))
		assertJSONEqual(t, got, `{"finished_at": null, "answers": []}`)
	})

	t.Run("8 記事がないときは、404 を返す", func(t *testing.T) {
		fake := &fakeAnswerService{err: fmt.Errorf("get answers: %w", answer.ErrArticleNotFound)}
		rec := serveGetAnswers(fake, getTestArticleID)
		assertErrorResponse(t, rec, http.StatusNotFound, "article_not_found", apiErrArticleNotFound.message)
	})

	t.Run("9 思わぬエラーのときは、500 を返す", func(t *testing.T) {
		rec := serveGetAnswers(&fakeAnswerService{err: errors.New("db is down")}, getTestArticleID)

		// 空の一覧を 200 で返さない。まだ読み終えていない記事と、見分けられなくなるため
		assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
	})
}
