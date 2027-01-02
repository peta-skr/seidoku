package question

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

type fakeGenerator struct {
	llmResult LLMResult
	err       error
	calls     int // Generate が呼ばれた回数
}

func (g *fakeGenerator) Generate(ctx context.Context, title, content string) (LLMResult, error) {
	g.calls++
	return g.llmResult, g.err
}

func TestMake(t *testing.T) {
	t.Run("1 全部が検証を通れば、全部保存される", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		g := fakeGenerator{
			llmResult: LLMResult{
				Questions: []Question{
					verifyQuestionA, verifyQuestionB, verifyQuestionC,
				},
			},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		if err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
			t.Fatalf("Make: %v", err)
		}

		gotQuestions := selectSavedQuestions(t, ctx, pool, articleID)
		gotArticleResult := selectArticleResult(t, ctx, pool, articleID)

		makeTestQuestions := []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionA),
			VerifiedQuestion(verifyQuestionB),
			VerifiedQuestion(verifyQuestionC),
		}

		if want := sortedEvidence(makeTestQuestions); !reflect.DeepEqual(gotQuestions, want) {
			t.Errorf("saved questions:\n got %+v\nwant %+v", gotQuestions, want)
		}

		if !gotArticleResult.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if gotArticleResult.reason.Valid {
			t.Errorf("questions_failure_reason = %q, want NULL", gotArticleResult.reason.String)
		}
	})

	t.Run("2 検証を通ったのがちょうど2問なら、その2問だけ保存される", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		// 4問のうち、B と C を元にした2問は、引用が本文にない
		g := fakeGenerator{
			llmResult: LLMResult{
				Questions: []Question{
					verifyQuestionA,
					changedQuestion(verifyQuestionB, func(q *Question) {
						q.Evidence[0].Quote = "この文は、本文にありません。"
					}),
					changedQuestion(verifyQuestionC, func(q *Question) {
						q.Evidence[0].Quote = "この文は、本文にありません。"
					}),
					verifyQuestionC,
				},
			},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		if err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
			t.Fatalf("Make: %v", err)
		}

		gotQuestions := selectSavedQuestions(t, ctx, pool, articleID)
		gotArticleResult := selectArticleResult(t, ctx, pool, articleID)

		makeTestQuestions := []VerifiedQuestion{
			VerifiedQuestion(verifyQuestionA),
			VerifiedQuestion(verifyQuestionC),
		}

		if want := sortedEvidence(makeTestQuestions); !reflect.DeepEqual(gotQuestions, want) {
			t.Errorf("saved questions:\n got %+v\nwant %+v", gotQuestions, want)
		}

		if !gotArticleResult.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if gotArticleResult.reason.Valid {
			t.Errorf("questions_failure_reason = %q, want NULL", gotArticleResult.reason.String)
		}
	})

	t.Run("3 検証を通ったのが1問だけなら、決まった文の理由が残る", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		// LLM は理由を返さない（NotGeneratedReason は空のまま）
		g := fakeGenerator{
			llmResult: LLMResult{
				Questions: []Question{
					verifyQuestionA,
					changedQuestion(verifyQuestionB, func(q *Question) {
						q.Evidence[0].Quote = "この文は、本文にありません。"
					}),
				},
			},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		if err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
			t.Fatalf("Make: %v", err)
		}

		gotArticleResult := selectArticleResult(t, ctx, pool, articleID)

		// 検証を通った1問も、保存しない
		if got := countQuestions(t, ctx, pool, articleID); got != 0 {
			t.Errorf("questions = %d, want 0", got)
		}

		if !gotArticleResult.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if got := gotArticleResult.reason.String; got != defaultFailureReason {
			t.Errorf("questions_failure_reason = %q, want %q", got, defaultFailureReason)
		}
	})

	t.Run("4 LLM が問い0個と理由を返したら、LLM の理由が残る", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		const llmReason = "リンクの一覧だけで、問いにできる説明がありません。"
		g := fakeGenerator{
			llmResult: LLMResult{
				Questions:          []Question{},
				NotGeneratedReason: llmReason,
			},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		if err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
			t.Fatalf("Make: %v", err)
		}

		gotArticleResult := selectArticleResult(t, ctx, pool, articleID)

		if got := countQuestions(t, ctx, pool, articleID); got != 0 {
			t.Errorf("questions = %d, want 0", got)
		}

		if !gotArticleResult.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		// 決まった文（defaultFailureReason）ではなく、LLM の理由が残る
		if got := gotArticleResult.reason.String; got != llmReason {
			t.Errorf("questions_failure_reason = %q, want %q", got, llmReason)
		}
	})

	t.Run("5. モデルが断ったら、理由を残して nil", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		g := fakeGenerator{
			err: &GenerateError{Kind: GenerateRefused},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		if err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
			t.Fatalf("Make: %v", err)
		}

		gotArticleResult := selectArticleResult(t, ctx, pool, articleID)

		// モデルが生成を断ったので、問いは1問も保存しない
		if got := countQuestions(t, ctx, pool, articleID); got != 0 {
			t.Errorf("questions = %d, want 0", got)
		}

		if !gotArticleResult.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if got := gotArticleResult.reason.String; got != refusedFailureReason {
			t.Errorf("questions_failure_reason = %q, want %q", got, refusedFailureReason)
		}
	})

	t.Run("6. 理由を残さない失敗", func(t *testing.T) {
		tests := []struct {
			name string
			kind GenerateErrorKind
		}{
			{name: "つながらない、混雑、時間切れ", kind: GenerateUnavailable},
			{name: "API キーの誤り、クレジット切れ", kind: GenerateRequestRejected},
			{name: "返事が JSON として読めない", kind: GenerateInvalidOutput},
			{name: "出力が上限で切れた", kind: GenerateTruncated},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := context.Background()
				pool := testdb.New(t)
				articleID := insertTestArticle(t, ctx, pool, "a")

				g := fakeGenerator{
					err: &GenerateError{Kind: tt.kind},
				}

				maker := NewMaker(&g, pool, &fakeLimiter{})

				err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent)
				var ge *GenerateError
				if !errors.As(err, &ge) {
					t.Fatalf("Make: %v", err)
				}

				if ge.Kind != tt.kind {
					t.Errorf("Make: %v, want %v", ge.Kind, tt.kind)
				}

				// やり直せば通るかもしれない失敗なので、記事には何も残さない
				assertNothingSaved(t, ctx, pool, articleID)
			})
		}
	})

	t.Run("7 本文が上限を1字超えたら、生成の部品を呼ばずに、理由が残る", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		g := fakeGenerator{}
		maker := NewMaker(&g, pool, &fakeLimiter{})

		// 上限を1字超える本文を作る
		content := strings.Repeat("あ", maxContentChars+1)

		if err := maker.Make(ctx, makeTestUserID, articleID, "長い記事", content); err != nil {
			t.Fatalf("Make: %v", err)
		}

		// LLM を呼んでいない
		if g.calls != 0 {
			t.Errorf("Generate calls = %d, want 0", g.calls)
		}

		// 問いは0で、日時と理由が入っている
		if got := countQuestions(t, ctx, pool, articleID); got != 0 {
			t.Errorf("questions = %d, want 0", got)
		}
		gotArticleResult := selectArticleResult(t, ctx, pool, articleID)
		if !gotArticleResult.generatedAt.Valid {
			t.Errorf("questions_generated_at is NULL, want a time")
		}
		if got := gotArticleResult.reason.String; got != tooLongFailureReason {
			t.Errorf("questions_failure_reason = %q, want %q", got, tooLongFailureReason)
		}
	})

	t.Run("8 本文がちょうど上限なら、生成の部品が呼ばれる", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		g := fakeGenerator{}
		maker := NewMaker(&g, pool, &fakeLimiter{})

		// ちょうど上限の本文を作る
		content := strings.Repeat("あ", maxContentChars)

		if err := maker.Make(ctx, makeTestUserID, articleID, "長い記事", content); err != nil {
			t.Fatalf("Make: %v", err)
		}

		// LLM を呼んでいる
		if g.calls != 1 {
			t.Errorf("Generate calls = %d, want 1", g.calls)
		}
	})

	t.Run("9 記事にもう日時が入っていたら、nil を返し、中身は変わらない", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		articleID := insertTestArticle(t, ctx, pool, "a")

		// 先に、別の問いを保存しておく
		if err := SaveQuestions(ctx, pool, articleID, saveTestQuestions, ""); err != nil {
			t.Fatalf("SaveQuestions: %v", err)
		}
		before := selectArticleResult(t, ctx, pool, articleID)

		g := fakeGenerator{
			llmResult: LLMResult{
				Questions: []Question{
					verifyQuestionA, verifyQuestionB, verifyQuestionC,
				},
			},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		if err := maker.Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
			t.Fatalf("Make: %v", err)
		}

		gotQuestions := selectSavedQuestions(t, ctx, pool, articleID)
		if want := sortedEvidence(saveTestQuestions); !reflect.DeepEqual(gotQuestions, want) {
			t.Errorf("saved questions:\n got %+v\nwant %+v", gotQuestions, want)
		}

		after := selectArticleResult(t, ctx, pool, articleID)
		if !after.generatedAt.Time.Equal(before.generatedAt.Time) {
			t.Errorf("questions_generated_at = %v, want %v", after.generatedAt.Time, before.generatedAt.Time)
		}
		if after.reason.Valid {
			t.Errorf("questions_failure_reason = %q, want NULL", after.reason.String)
		}
	})

	t.Run("10 記事の ID が DB になければ、エラーになる", func(t *testing.T) {
		ctx := context.Background()
		pool := testdb.New(t)
		// 別の記事はある。その記事にも、何も入らないことを見る
		otherID := insertTestArticle(t, ctx, pool, "a")

		g := fakeGenerator{
			llmResult: LLMResult{
				Questions: []Question{
					verifyQuestionA, verifyQuestionB, verifyQuestionC,
				},
			},
		}

		maker := NewMaker(&g, pool, &fakeLimiter{})

		err := maker.Make(ctx, makeTestUserID, unknownArticleID, "Go の context", verifyTestContent)
		if !errors.Is(err, errArticleNotFound) {
			t.Errorf("Make error = %v, want errArticleNotFound", err)
		}

		assertNothingSaved(t, ctx, pool, otherID)
	})
}
