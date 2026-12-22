package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/peta-skr/seidoku/backend/internal/article"
	"github.com/peta-skr/seidoku/backend/internal/question"
)

// fakeQuestionService は QuestionService の偽物。決めておいた問い、要点、エラーをそのまま返す。
type fakeQuestionService struct {
	questions []question.ArticleQuestion   // ListByArticle が返す問い
	keyPoints []question.QuestionKeyPoints // ListKeyPointsByArticle が返す要点と根拠
	err       error                        // どちらのメソッドも返すエラー
	called    bool                         // どちらかのメソッドが呼ばれたか
	gotID     string                       // 呼ばれたメソッドに渡された記事の ID
}

func (q *fakeQuestionService) ListByArticle(ctx context.Context, articleID string) ([]question.ArticleQuestion, error) {
	q.called = true
	q.gotID = articleID
	return q.questions, q.err
}

func (q *fakeQuestionService) ListKeyPointsByArticle(ctx context.Context, articleID string) ([]question.QuestionKeyPoints, error) {
	q.called = true
	q.gotID = articleID
	return q.keyPoints, q.err
}

// テストで使う記事の ID と、問い。問いの文は自作。
const getTestArticleID = "0193b3c4-7a5e-7c1f-9d2a-4b6e8f0a1c3d"

var getTestQuestions = []question.ArticleQuestion{
	{ID: "0193b3c4-8000-7000-8000-000000000001", Body: "context は、何を関数の間で伝えるための仕組みか。"},
	{ID: "0193b3c4-8000-7000-8000-000000000002", Body: "context を構造体のフィールドに持たせないほうがよいのは、なぜか。"},
	{ID: "0193b3c4-8000-7000-8000-000000000003", Body: "WithCancel が返す cancel を呼ばないと、何が起きるか。"},
}

// serveGet は、GET /articles/{id} を、本番と同じパターンで登録した mux に通す。
// h.Get を直接呼ばないのは、パスの {id} がハンドラに届くことも確かめるため。
func serveGet(h *ArticleHandler, id string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /articles/{id}", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/articles/"+id, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// decodeGetResponse は、成功の応答を map に読み戻す。ステータスと Content-Type も確かめる。
// 構造体ではなく map に読むのは、キーが「ない」のか「あって null」なのかを見分けるため。
func decodeGetResponse(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Fatalf("Status code: %d, want 200\n本文: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type: %q, want %q", got, "application/json")
	}

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("応答を JSON として読めない: %v\n本文: %s", err, rec.Body.String())
	}
	return got
}

// keysOf は、m のキーを名前の順に並べて返す。
func keysOf(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Get が、記事と問いを、決めた形の応答に直すことを確かめる。
func TestGet(t *testing.T) {

	t.Run("問いがある記事は、題、元の記事の URL、問いを、渡された順に返す", func(t *testing.T) {
		generatedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		fakeArticle := &fakeArticleService{
			article: article.Article{
				ID:    getTestArticleID,
				Title: "Go の context を読む",
				// 整える前の形（www. あり、末尾の / あり）のまま返ることを見る
				SourceURL:            "https://www.example.com/articles/go-context/",
				QuestionsGeneratedAt: &generatedAt,
			},
		}
		fakeQuestions := &fakeQuestionService{questions: getTestQuestions}

		rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)
		got := decodeGetResponse(t, rec)

		// パスの ID が、記事を引く処理に届いているか
		if fakeArticle.gotID != getTestArticleID {
			t.Errorf("Get に渡された ID = %q, want %q", fakeArticle.gotID, getTestArticleID)
		}
		// 問いは、見つかった記事の ID で引く
		if fakeQuestions.gotID != getTestArticleID {
			t.Errorf("ListByArticle に渡された ID = %q, want %q", fakeQuestions.gotID, getTestArticleID)
		}

		if got["id"] != getTestArticleID {
			t.Errorf("id = %v, want %q", got["id"], getTestArticleID)
		}
		if got["title"] != fakeArticle.article.Title {
			t.Errorf("title = %v, want %q", got["title"], fakeArticle.article.Title)
		}
		if got["source_url"] != fakeArticle.article.SourceURL {
			t.Errorf("source_url = %v, want %q", got["source_url"], fakeArticle.article.SourceURL)
		}
		if got["questions_generated_at"] != "2026-12-19T10:00:00Z" {
			t.Errorf("questions_generated_at = %v, want %q", got["questions_generated_at"], "2026-12-19T10:00:00Z")
		}
		if v, ok := got["questions_failure_reason"]; !ok || v != nil {
			t.Errorf("questions_failure_reason = %v（キーがある: %t）, want null", v, ok)
		}

		// 問いは、ListByArticle が返した順のまま、id と body を返す
		questions, ok := got["questions"].([]any)
		if !ok {
			t.Fatalf("questions が配列ではない: %v", got["questions"])
		}
		if len(questions) != len(getTestQuestions) {
			t.Fatalf("questions の数 = %d, want %d", len(questions), len(getTestQuestions))
		}
		for i, want := range getTestQuestions {
			q, ok := questions[i].(map[string]any)
			if !ok {
				t.Fatalf("questions[%d] がオブジェクトではない: %v", i, questions[i])
			}
			if q["id"] != want.ID {
				t.Errorf("questions[%d].id = %v, want %q", i, q["id"], want.ID)
			}
			if q["body"] != want.Body {
				t.Errorf("questions[%d].body = %v, want %q", i, q["body"], want.Body)
			}
		}
	})

	t.Run("応答に、要点と根拠のキーがない", func(t *testing.T) {
		generatedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		fakeArticle := &fakeArticleService{
			article: article.Article{
				ID:                   getTestArticleID,
				Title:                "Go の context を読む",
				SourceURL:            "https://example.com/articles/go-context",
				QuestionsGeneratedAt: &generatedAt,
			},
		}
		fakeQuestions := &fakeQuestionService{questions: getTestQuestions}

		rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)
		got := decodeGetResponse(t, rec)

		// 返すキーを、決めたものだけに限る。記事の本文や、問いの答えになるものが、あとから紛れ込まないようにする
		wantKeys := []string{"id", "questions", "questions_failure_reason", "questions_generated_at", "source_url", "title"}
		if keys := keysOf(got); !reflect.DeepEqual(keys, wantKeys) {
			t.Errorf("応答のキー = %v, want %v", keys, wantKeys)
		}

		questions, ok := got["questions"].([]any)
		if !ok {
			t.Fatalf("questions が配列ではない: %v", got["questions"])
		}
		wantQuestionKeys := []string{"body", "id"}
		for i, v := range questions {
			q, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("questions[%d] がオブジェクトではない: %v", i, v)
			}
			if keys := keysOf(q); !reflect.DeepEqual(keys, wantQuestionKeys) {
				t.Errorf("questions[%d] のキー = %v, want %v", i, keys, wantQuestionKeys)
			}
		}
	})

	t.Run("まだ問いを作っていない記事は、200 で、問いが空、日時と理由が null", func(t *testing.T) {
		fakeArticle := &fakeArticleService{
			article: article.Article{
				ID:        getTestArticleID,
				Title:     "Go の context を読む",
				SourceURL: "https://example.com/articles/go-context",
			},
		}
		// 本物の Reader は、問いがないと空の配列を返す。nil でも [] になることを見るため、ここでは nil を返す
		fakeQuestions := &fakeQuestionService{questions: nil}

		rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)
		got := decodeGetResponse(t, rec)

		assertEmptyQuestions(t, got)

		if v, ok := got["questions_generated_at"]; !ok || v != nil {
			t.Errorf("questions_generated_at = %v（キーがある: %t）, want null", v, ok)
		}
		if v, ok := got["questions_failure_reason"]; !ok || v != nil {
			t.Errorf("questions_failure_reason = %v（キーがある: %t）, want null", v, ok)
		}
	})

	t.Run("問いを作れなかった記事は、200 で、問いが空、理由が入る", func(t *testing.T) {
		generatedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		const reason = "根拠のある問いが2問に満たなかった"
		fakeArticle := &fakeArticleService{
			article: article.Article{
				ID:                     getTestArticleID,
				Title:                  "短いメモ",
				SourceURL:              "https://example.com/articles/short-note",
				QuestionsGeneratedAt:   &generatedAt,
				QuestionsFailureReason: reason,
			},
		}
		fakeQuestions := &fakeQuestionService{questions: []question.ArticleQuestion{}}

		rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)
		got := decodeGetResponse(t, rec)

		assertEmptyQuestions(t, got)

		if got["questions_generated_at"] != "2026-12-19T10:00:00Z" {
			t.Errorf("questions_generated_at = %v, want %q", got["questions_generated_at"], "2026-12-19T10:00:00Z")
		}
		if got["questions_failure_reason"] != reason {
			t.Errorf("questions_failure_reason = %v, want %q", got["questions_failure_reason"], reason)
		}
	})

	// 記事を引く処理は、ID が DB にないときも、UUID として読めないときも、article.ErrNotFound を返す（internal/article のテストで確かめる）。
	// ここでは、そのエラーが 404 になることと、パスの ID がそのまま渡ることを見る
	notFoundTests := []struct {
		name string
		id   string
	}{
		{name: "記事の ID が DB にないときは 404", id: "0193b3c4-ffff-7fff-bfff-ffffffffffff"},
		{name: "ID が UUID として読めないときは 404", id: "not-a-uuid"},
	}
	for _, tt := range notFoundTests {
		t.Run(tt.name, func(t *testing.T) {
			fakeArticle := &fakeArticleService{
				// 本物と同じく、包んだエラーを返す
				err: fmt.Errorf("%w: %s", article.ErrNotFound, tt.id),
			}
			fakeQuestions := &fakeQuestionService{questions: getTestQuestions}

			rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), tt.id)

			if fakeArticle.gotID != tt.id {
				t.Errorf("Get に渡された ID = %q, want %q", fakeArticle.gotID, tt.id)
			}
			// 記事がないのに、問いを引きにいかない
			if fakeQuestions.called {
				t.Errorf("ListByArticle が呼ばれた")
			}

			assertErrorResponse(t, rec, http.StatusNotFound, "article_not_found", apiErrArticleNotFound.message)
		})
	}

	t.Run("記事を引くところで知らないエラーが起きたら 500", func(t *testing.T) {
		fakeArticle := &fakeArticleService{
			err: errors.New("db is down"),
		}
		fakeQuestions := &fakeQuestionService{questions: getTestQuestions}

		rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)

		if fakeQuestions.called {
			t.Errorf("ListByArticle が呼ばれた")
		}

		assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
	})

	t.Run("問いを引くところで知らないエラーが起きたら 500", func(t *testing.T) {
		fakeArticle := &fakeArticleService{
			article: article.Article{
				ID:        getTestArticleID,
				Title:     "Go の context を読む",
				SourceURL: "https://example.com/articles/go-context",
			},
		}
		fakeQuestions := &fakeQuestionService{
			err: errors.New("db is down"),
		}

		rec := serveGet(NewArticleHandler(fakeArticle, fakeQuestions), getTestArticleID)

		// 記事だけを 200 で返さない。問いが空の記事と、見分けられなくなるため
		assertErrorResponse(t, rec, http.StatusInternalServerError, "internal_error", apiErrInternal.message)
	})
}

// assertEmptyQuestions は、応答の questions が、空の配列（[]）であることを確かめる。
// キーがない応答や null では、画面側が配列として扱えない。
func assertEmptyQuestions(t *testing.T, got map[string]any) {
	t.Helper()

	v, ok := got["questions"]
	if !ok {
		t.Errorf("questions のキーがない")
		return
	}
	questions, ok := v.([]any)
	if !ok {
		t.Errorf("questions = %v, want []（空の配列）", v)
		return
	}
	if len(questions) != 0 {
		t.Errorf("questions の数 = %d, want 0", len(questions))
	}
}
