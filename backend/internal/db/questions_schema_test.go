package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// articleWithQuestions は、記事1つと、その問い・要点・根拠の引用のテストデータ。
type articleWithQuestions struct {
	article   testData       // 記事の行。型と入れる関数は registered_article_test.go のものを使う
	questions []questionData // 並び順が、記事の中での順番（position、1始まり）になる
}

// questionData は、問い1つ分のテストデータ。
type questionData struct {
	body      string
	keyPoints []string    // 要点の文。並び順が、問いの中での順番（position、1始まり）になる
	quotes    []quoteData // 根拠の引用。順番は持たない
}

// quoteData は、根拠の引用1つ分のテストデータ。
type quoteData struct {
	quote   string
	heading string // 引用がある位置の見出し。ないときは空文字
}

// 記事 A は、問いが2つある記事。引用はどれも content の中にある文で、
// heading は引用がある位置の見出しにしてある。
//
// 問いを2つにしてあるのは、問い1の引用と問い2の要点のように、
// 別々の問いのものを組み合わせるケースを作れるようにするため。
var articleWithQuestionsA = articleWithQuestions{
	article: testData{
		finalURL: "https://example.com/articles/go-context",
		title:    "Go の context を理解する",
		content: "## context とは\n\n" +
			"Go の context は、キャンセルと期限を関数の間で伝える仕組みです。" +
			"HTTP サーバーでは、リクエストごとに context が作られ、利用者が接続を切るとキャンセルされます。\n\n" +
			"## 渡し方\n\n" +
			"context は関数の最初の引数で渡します。" +
			"構造体のフィールドに入れると、どの処理の context なのかが分からなくなるためです。",
		contentHash:            "hash-a",
		questionsGeneratedAt:   time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
		questionsFailureReason: pgtype.Text{String: "", Valid: false},
		articleURL:             "https://example.com/go-context",
	},
	questions: []questionData{
		{
			body: "context は何を伝える仕組みか。HTTP サーバーでは、いつキャンセルされるか。",
			keyPoints: []string{
				"キャンセルと期限を、関数の間で伝える",
				"利用者が接続を切ると、キャンセルされる",
			},
			quotes: []quoteData{
				{
					quote:   "Go の context は、キャンセルと期限を関数の間で伝える仕組みです。",
					heading: "context とは",
				},
				{
					quote:   "利用者が接続を切るとキャンセルされます。",
					heading: "context とは",
				},
			},
		},
		{
			body: "context を構造体のフィールドに入れず、引数で渡すのはなぜか。",
			keyPoints: []string{
				"関数の最初の引数で渡す",
				"フィールドに入れると、どの処理の context なのかが分からなくなる",
			},
			quotes: []quoteData{
				{
					quote:   "構造体のフィールドに入れると、どの処理の context なのかが分からなくなるためです。",
					heading: "渡し方",
				},
			},
		},
	},
}

// 記事 B は、A とは関係のない記事。A だけを消したり探したりしたときに、
// ほかの記事の行が巻き込まれないことを見るために使う。
//
// 見出しのない記事なので、引用の heading はどれも空文字にしてある。
var articleWithQuestionsB = articleWithQuestions{
	article: testData{
		finalURL: "https://example.com/articles/go-error-wrapping",
		title:    "Go のエラーを包む",
		content: "fmt.Errorf の %w でエラーを包むと、元のエラーを残したまま説明を足せます。" +
			"包んだエラーは errors.Is で元のエラーと比べられます。" +
			"== で比べると、包んだ時点で一致しなくなります。",
		contentHash:            "hash-b",
		questionsGeneratedAt:   time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC),
		questionsFailureReason: pgtype.Text{String: "", Valid: false},
		articleURL:             "https://example.com/articles/go-error-wrapping",
	},
	questions: []questionData{
		{
			body: "%w でエラーを包むと、何ができるか。",
			keyPoints: []string{
				"元のエラーを残せる",
				"説明を足せる",
			},
			quotes: []quoteData{
				{
					quote:   "fmt.Errorf の %w でエラーを包むと、元のエラーを残したまま説明を足せます。",
					heading: "",
				},
			},
		},
		{
			body: "包んだエラーを、== ではなく errors.Is で比べるのはなぜか。",
			keyPoints: []string{
				"errors.Is は、包んだエラーを元のエラーと比べられる",
				"== は、包んだ時点で一致しなくなる",
			},
			quotes: []quoteData{
				{
					quote:   "包んだエラーは errors.Is で元のエラーと比べられます。",
					heading: "",
				},
				{
					quote:   "== で比べると、包んだ時点で一致しなくなります。",
					heading: "",
				},
			},
		},
	},
}

// insertedArticle は、insertArticleWithQuestions が入れた行の ID。
type insertedArticle struct {
	id        pgtype.UUID
	questions []insertedQuestion // テストデータの questions と同じ並び順
}

// insertedQuestion は、問い1つと、その要点・引用の ID。
type insertedQuestion struct {
	id        pgtype.UUID
	keyPoints []pgtype.UUID // テストデータの keyPoints と同じ並び順
	quotes    []pgtype.UUID // テストデータの quotes と同じ並び順
}

// insertArticleWithQuestions は、記事と、その問い・要点・根拠の引用を入れて、入れた行の ID を返す。
//
// 引用と要点の結び付き（evidence_key_points）は入れない。入るか断られるかを
// テストが確かめる行なので、テストの側で入れる。
func insertArticleWithQuestions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data articleWithQuestions) insertedArticle {
	t.Helper()

	inserted := insertedArticle{id: insertArticle(t, ctx, pool, data.article)}

	for i, q := range data.questions {
		var question insertedQuestion
		err := pool.QueryRow(ctx,
			"INSERT INTO questions (article_id, position, body) VALUES ($1, $2, $3) RETURNING id",
			inserted.id, i+1, q.body,
		).Scan(&question.id)
		if err != nil {
			t.Fatalf("insert question %d of %q: %v", i+1, data.article.title, err)
		}

		for j, body := range q.keyPoints {
			var id pgtype.UUID
			err := pool.QueryRow(ctx,
				"INSERT INTO key_points (question_id, position, body) VALUES ($1, $2, $3) RETURNING id",
				question.id, j+1, body,
			).Scan(&id)
			if err != nil {
				t.Fatalf("insert key point %d of question %d of %q: %v", j+1, i+1, data.article.title, err)
			}
			question.keyPoints = append(question.keyPoints, id)
		}

		for j, quote := range q.quotes {
			var id pgtype.UUID
			err := pool.QueryRow(ctx,
				"INSERT INTO evidence_quotes (question_id, quote, heading) VALUES ($1, $2, $3) RETURNING id",
				question.id, quote.quote, quote.heading,
			).Scan(&id)
			if err != nil {
				t.Fatalf("insert evidence quote %d of question %d of %q: %v", j+1, i+1, data.article.title, err)
			}
			question.quotes = append(question.quotes, id)
		}

		inserted.questions = append(inserted.questions, question)
	}

	return inserted
}

// insertEvidenceKeyPoint は、引用と要点の結び付きを1つ入れる。
//
// insertArticleWithQuestions と違い、エラーでテストを止めずに返す。
// 入るか断られるかがテストの確かめる対象で、断られるのが正しいケースがあるため。
func insertEvidenceKeyPoint(ctx context.Context, pool *pgxpool.Pool, data evidenceKeyPointsData) error {
	_, err := pool.Exec(ctx,
		"INSERT INTO evidence_key_points (question_id, evidence_quote_id, key_point_id) VALUES ($1, $2, $3)",
		data.questionID, data.evidenceQuoteID, data.keyPointID)

	return err
}

// evidenceKeyPointsData は、evidence_key_points に入れる行1つ分のデータ。
type evidenceKeyPointsData struct {
	questionID      pgtype.UUID // 複合 FK の一部。引用と要点の両方が、この問いのものでなければ入らない
	evidenceQuoteID pgtype.UUID
	keyPointID      pgtype.UUID
}

// 引用と要点の結び付きは、どちらも同じ問いのものでなければ入れられないことを確かめる。
// 複合 FK が2本とも働いていることを、断った制約の名前で見分ける。
func TestEvidenceKeyPointsRejectsOtherQuestion(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)

	tests := []struct {
		name  string
		input evidenceKeyPointsData
		want  string // 断る制約の名前。空文字は、断られずに入ること
	}{
		{
			name: "同じ問いどうし",
			input: evidenceKeyPointsData{
				questionID:      a.questions[0].id,
				evidenceQuoteID: a.questions[0].quotes[0],
				keyPointID:      a.questions[0].keyPoints[0],
			},
			want: "",
		},
		{
			name: "別の問いの要点",
			input: evidenceKeyPointsData{
				questionID:      a.questions[0].id,
				evidenceQuoteID: a.questions[0].quotes[0],
				keyPointID:      a.questions[1].keyPoints[0],
			},
			want: "evidence_key_points_question_id_key_point_id_fkey",
		},
		{
			name: "同じ組で問いを変える",
			input: evidenceKeyPointsData{
				questionID:      a.questions[1].id,
				evidenceQuoteID: a.questions[0].quotes[0],
				keyPointID:      a.questions[1].keyPoints[0],
			},
			want: "evidence_key_points_question_id_evidence_quote_id_fkey",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := insertEvidenceKeyPoint(ctx, pool, tt.input)

			// 入るはずのケース：エラーがないことを見る
			if tt.want == "" {
				if err != nil {
					t.Errorf("insert evidence_key_point: %v", err)
				}
				return
			}

			// 断られるはずのケース：外部キー違反で、制約名が want と同じことを見る
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				// err が nil なら、断られるはずの行が入ってしまっている
				t.Fatalf("insert evidence_key_point error = %v, want foreign key violation of %s", err, tt.want)
			}

			// 外部キー違反(23503)
			if pgErr.Code != "23503" || pgErr.ConstraintName != tt.want {
				t.Errorf("insert evidence_key_point error: %v, want = %s", err, tt.want)
			}
		})
	}
}

// 記事を消すと、その記事の問い・要点・根拠の引用・結び付きも一緒に消えることを確かめる。
// 記事 B は消さずに残し、ほかの記事の行が巻き込まれないことも見る。
func TestDeleteArticleCascades(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)
	b := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsB)

	// 結び付きも A と B に1つずつ入れておく。insertArticleWithQuestions は
	// evidence_key_points を入れないので、ここで入れないと、消えることも残ることも見られない。
	links := []evidenceKeyPointsData{
		{
			questionID:      a.questions[0].id,
			evidenceQuoteID: a.questions[0].quotes[0],
			keyPointID:      a.questions[0].keyPoints[0],
		},
		{
			questionID:      b.questions[0].id,
			evidenceQuoteID: b.questions[0].quotes[0],
			keyPointID:      b.questions[0].keyPoints[0],
		},
	}
	for _, link := range links {
		if err := insertEvidenceKeyPoint(ctx, pool, link); err != nil {
			t.Fatalf("insert evidence_key_point: %v", err)
		}
	}

	// 記事 A だけを消す。
	// ON DELETE CASCADE が欠けていると、行が残るのではなく、この DELETE が外部キー違反のエラーになる。
	// ただし、evidence_key_points から evidence_quotes への FK の CASCADE だけは、外してもここを通る。
	// 要点の側の CASCADE が先に結び付きの行を消すため。
	if _, err := pool.Exec(ctx, "DELETE FROM articles WHERE id = $1", a.id); err != nil {
		t.Fatalf("delete article A: %v", err)
	}

	// A の行が消えていることを見る。
	// questions は記事の ID で、ほかの3つは問い1の ID で絞る（結び付きは問い1にしか入れていない）。
	if got := countRows(t, ctx, pool, "questions", "article_id", a.id); got != 0 {
		t.Errorf("questions of A = %d, want 0", got)
	}
	if got := countRows(t, ctx, pool, "key_points", "question_id", a.questions[0].id); got != 0 {
		t.Errorf("key_points of A = %d, want 0", got)
	}
	if got := countRows(t, ctx, pool, "evidence_quotes", "question_id", a.questions[0].id); got != 0 {
		t.Errorf("evidence_quotes of A = %d, want 0", got)
	}
	if got := countRows(t, ctx, pool, "evidence_key_points", "question_id", a.questions[0].id); got != 0 {
		t.Errorf("evidence_key_points of A = %d, want 0", got)
	}

	// B の行が残っていることを見る。一部だけ消えた場合も捕まえるため、入れた数と比べる。
	if got, want := countRows(t, ctx, pool, "questions", "article_id", b.id), len(b.questions); got != want {
		t.Errorf("questions of B = %d, want %d", got, want)
	}
	if got, want := countRows(t, ctx, pool, "key_points", "question_id", b.questions[0].id), len(b.questions[0].keyPoints); got != want {
		t.Errorf("key_points of B = %d, want %d", got, want)
	}
	if got, want := countRows(t, ctx, pool, "evidence_quotes", "question_id", b.questions[0].id), len(b.questions[0].quotes); got != want {
		t.Errorf("evidence_quotes of B = %d, want %d", got, want)
	}
	// 結び付きは、上の links で B に1つだけ入れている。
	if got := countRows(t, ctx, pool, "evidence_key_points", "question_id", b.questions[0].id); got != 1 {
		t.Errorf("evidence_key_points of B = %d, want 1", got)
	}
}

// countRows は、table の行のうち、column が id と同じものを数える。
//
// テーブル名と列名はプレースホルダーで渡せないので、文字列として SQL に入れている。
// テストの中に書いた決まった名前だけを渡すこと。
func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table, column string, id pgtype.UUID) int {
	t.Helper()

	var cnt int
	query := fmt.Sprintf("select count(*) from %s where %s = $1", table, column)
	if err := pool.QueryRow(ctx, query, id).Scan(&cnt); err != nil {
		t.Fatalf("select %s: %v", table, err)
	}
	return cnt
}
