package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/answer"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// サブテストの名前の先頭の番号は、Issue #29 のテストケースの一覧の番号。

// fakeAnswerService は AnswerService の偽物。渡された値を覚えておき、決めておいた記録やエラーを返す。
type fakeAnswerService struct {
	record     answer.Record // Get が返す記録
	err        error         // Finish と Get が返すエラー
	called     bool          // Finish が呼ばれたか
	gotUser    string
	gotArticle string
	gotAnswers []answer.Answer
}

func (f *fakeAnswerService) Finish(ctx context.Context, userID, articleID string, answers []answer.Answer) error {
	f.called = true
	f.gotUser, f.gotArticle, f.gotAnswers = userID, articleID, answers
	return f.err
}

func (f *fakeAnswerService) Get(ctx context.Context, userID, articleID string) (answer.Record, error) {
	f.gotUser, f.gotArticle = userID, articleID
	return f.record, f.err
}

// serveFinish は、POST /articles/{id}/answers を、本番と同じパターンで登録した mux に通す。
func serveFinish(s AnswerService, articleID, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /articles/{id}/answers", NewAnswerHandler(s).Finish)

	req := httptest.NewRequest(http.MethodPost, "/articles/"+articleID+"/answers", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const finishTestBody = `{"answers": [
	{"question_id": "0193b3c4-8000-7000-8000-000000000001", "answer": "止める合図と期限", "gave_up": false},
	{"question_id": "0193b3c4-8000-7000-8000-000000000002", "answer": "", "gave_up": true}
]}`

func TestFinish(t *testing.T) {
	t.Run("16 正しい要求は、利用者、記事、答えを渡して、本文なしの 204 を返す", func(t *testing.T) {
		fake := &fakeAnswerService{}
		rec := serveFinish(fake, getTestArticleID, finishTestBody)

		if rec.Code != http.StatusNoContent {
			t.Errorf("Status code: %d, want 204", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("本文 = %q, want 空", rec.Body.String())
		}
		if fake.gotUser != phase1UserID {
			t.Errorf("渡された利用者の ID = %q, want %q", fake.gotUser, phase1UserID)
		}
		if fake.gotArticle != getTestArticleID {
			t.Errorf("渡された記事の ID = %q, want %q", fake.gotArticle, getTestArticleID)
		}
		want := []answer.Answer{
			{QuestionID: "0193b3c4-8000-7000-8000-000000000001", Text: "止める合図と期限"},
			{QuestionID: "0193b3c4-8000-7000-8000-000000000002", GaveUp: true},
		}
		if !reflect.DeepEqual(fake.gotAnswers, want) {
			t.Errorf("渡された答え = %+v, want %+v", fake.gotAnswers, want)
		}
	})

	// code は画面側が見分けに使う値なので、文字列で書く
	errorTests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{"17 問いが合わない、答えが0個", fmt.Errorf("finish: %w", answer.ErrQuestionsMismatch), http.StatusBadRequest, "invalid_request", apiErrInvalidRequest.message},
		{"17 答えが空", fmt.Errorf("finish: %w", answer.ErrEmptyAnswer), http.StatusBadRequest, "empty_answer", apiErrEmptyAnswer.message},
		{"18 記事が DB にない", fmt.Errorf("finish: %w", answer.ErrArticleNotFound), http.StatusNotFound, "article_not_found", apiErrArticleNotFound.message},
		{"知らないエラー", errors.New("connection refused"), http.StatusInternalServerError, "internal_error", apiErrInternal.message},
	}
	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveFinish(&fakeAnswerService{err: tt.err}, getTestArticleID, finishTestBody)
			assertErrorResponse(t, rec, tt.wantStatus, tt.wantCode, tt.wantMessage)
		})
	}

	t.Run("19 JSON として読めない要求は、400 で断り、記録しない", func(t *testing.T) {
		fake := &fakeAnswerService{}
		rec := serveFinish(fake, getTestArticleID, `{"answers": [`)

		assertErrorResponse(t, rec, http.StatusBadRequest, "invalid_request", apiErrInvalidRequest.message)
		if fake.called {
			t.Error("JSON を読めないのに、Finish が呼ばれた")
		}
	})
}

// 今の利用者の ID は、コードとマイグレーションの2か所にある。両方が同じことを、
// 本物の Service と DB につないで確かめる。食い違うと、外部キーで断られて 500 になる。
func TestFinishSavesAsPhase1User(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var articleID, questionID string
	err := pool.QueryRow(ctx,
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

	body := fmt.Sprintf(`{"answers": [{"question_id": %q, "answer": "答え", "gave_up": false}]}`, questionID)
	rec := serveFinish(answer.NewService(pool), articleID, body)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("Status code: %d, want 204\n本文: %s", rec.Code, rec.Body.String())
	}

	var saved string
	err = pool.QueryRow(ctx,
		"SELECT answer FROM question_answers WHERE user_id = $1 AND question_id = $2", phase1UserID, questionID,
	).Scan(&saved)
	if err != nil {
		t.Fatalf("select answer: %v", err)
	}
	if saved != "答え" {
		t.Errorf("answer = %q, want %q", saved, "答え")
	}
}
