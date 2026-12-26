package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// PostgreSQL のエラーコード。
const (
	uniqueViolation = "23505" // 一意の制約に当たった
	checkViolation  = "23514" // CHECK 制約に当たった
)

// 記事の行の読み方は3通りある（docs/data-model.md の1章）。
// 理由だけがあって日時がない行は、どの読み方にも当てはまらないので、CHECK 制約が断ることを確かめる。
func TestArticlesReasonRequiresGeneratedAt(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	now := pgtype.Timestamptz{Time: articleWithQuestionsA.article.questionsGeneratedAt, Valid: true}
	reason := pgtype.Text{String: "根拠のある問いが2問に満たなかった", Valid: true}

	tests := []struct {
		name        string
		generatedAt pgtype.Timestamptz
		reason      pgtype.Text
		want        string // 断る制約の名前。空文字は、断られずに入ること
	}{
		{
			name:        "日時も理由もない（まだ問いを作っていない）",
			generatedAt: pgtype.Timestamptz{},
			reason:      pgtype.Text{},
			want:        "",
		},
		{
			name:        "日時だけがある（問いを作れた）",
			generatedAt: now,
			reason:      pgtype.Text{},
			want:        "",
		},
		{
			name:        "日時と理由がある（問いを作れなかった）",
			generatedAt: now,
			reason:      reason,
			want:        "",
		},
		{
			name:        "理由だけがある",
			generatedAt: pgtype.Timestamptz{},
			reason:      reason,
			want:        "articles_reason_requires_generated_at_check",
		},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// final_url は一意なので、ケースごとに変える。source_url には同じ値を入れる（ここでは見ないため）
			finalURL := "https://example.com/articles/" + string(rune('a'+i))
			_, err := pool.Exec(ctx,
				`INSERT INTO articles (final_url, source_url, title, content, content_hash, questions_generated_at, questions_failure_reason)
				 VALUES ($1, $1, '題', '本文', 'hash', $2, $3)`,
				finalURL, tt.generatedAt, tt.reason)

			assertConstraint(t, err, checkViolation, tt.want)
		})
	}
}

// 同じ値を二度入れられないことを、一意の制約ごとに確かめる。
// どのケースも、記事 A が入った状態から、A の行と同じ値の行をもう1つ入れようとする。
func TestUniqueConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)

	tests := []struct {
		name string
		sql  string
		args []any
		want string // 断る制約の名前
	}{
		{
			name: "記事：取得したときの URL が同じ",
			sql:  "INSERT INTO articles (final_url, source_url, title, content, content_hash) VALUES ($1, $1, '題', '本文', 'hash')",
			args: []any{articleWithQuestionsA.article.finalURL},
			want: "articles_final_url_key",
		},
		{
			name: "記事を指す URL：入力された URL が同じ",
			sql:  "INSERT INTO article_urls (url, article_id) VALUES ($1, $2)",
			args: []any{articleWithQuestionsA.article.articleURL, a.id},
			want: "article_urls_url_key",
		},
		{
			name: "問い：同じ記事の中で、順番が同じ",
			sql:  "INSERT INTO questions (article_id, position, body) VALUES ($1, 1, '問い')",
			args: []any{a.id},
			want: "questions_article_id_position_key",
		},
		{
			name: "要点：同じ問いの中で、順番が同じ",
			sql:  "INSERT INTO key_points (question_id, position, body) VALUES ($1, 1, '要点')",
			args: []any{a.questions[0].id},
			want: "key_points_question_id_position_key",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, tt.sql, tt.args...)

			assertConstraint(t, err, uniqueViolation, tt.want)
		})
	}

	// 順番が同じでも、記事や問いが違えば入る。一意の制約が、順番だけにかかっていないことを見る
	t.Run("別の記事なら、同じ順番の問いと要点が入る", func(t *testing.T) {
		// 記事 B の問いと要点は、A と同じく 1 から順番が付く
		insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsB)
	})
}

// 順番（position）は1始まりなので、0 や負の数を入れられないことを確かめる。
func TestPositionMustBePositive(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)

	tests := []struct {
		name     string
		sql      string
		id       pgtype.UUID
		position int
		want     string // 断る制約の名前。空文字は、断られずに入ること
	}{
		{
			name:     "問いの順番が 0",
			sql:      "INSERT INTO questions (article_id, position, body) VALUES ($1, $2, '問い')",
			id:       a.id,
			position: 0,
			want:     "questions_position_check",
		},
		{
			name:     "問いの順番が負の数",
			sql:      "INSERT INTO questions (article_id, position, body) VALUES ($1, $2, '問い')",
			id:       a.id,
			position: -1,
			want:     "questions_position_check",
		},
		{
			name:     "要点の順番が 0",
			sql:      "INSERT INTO key_points (question_id, position, body) VALUES ($1, $2, '要点')",
			id:       a.questions[0].id,
			position: 0,
			want:     "key_points_position_check",
		},
		{
			name:     "要点の順番が負の数",
			sql:      "INSERT INTO key_points (question_id, position, body) VALUES ($1, $2, '要点')",
			id:       a.questions[0].id,
			position: -1,
			want:     "key_points_position_check",
		},
		{
			// 記事 A の問いは2つ、問い1の要点も2つなので、3 は空いている
			name:     "問いの順番が、空いている正の数",
			sql:      "INSERT INTO questions (article_id, position, body) VALUES ($1, $2, '問い')",
			id:       a.id,
			position: 3,
			want:     "",
		},
		{
			name:     "要点の順番が、空いている正の数",
			sql:      "INSERT INTO key_points (question_id, position, body) VALUES ($1, $2, '要点')",
			id:       a.questions[0].id,
			position: 3,
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, tt.sql, tt.id, tt.position)

			assertConstraint(t, err, checkViolation, tt.want)
		})
	}
}

// 引用の見出しを指定せずに入れると、NULL ではなく空文字が入ることを確かめる。
// 「見出しがない」は空文字で表す、と決めている（docs/data-model.md の1章）。
func TestEvidenceQuoteHeadingDefault(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)

	// heading を *string で受ける。NULL なら nil になるので、空文字と見分けられる
	var heading *string
	err := pool.QueryRow(ctx,
		"INSERT INTO evidence_quotes (question_id, quote) VALUES ($1, '引用') RETURNING heading",
		a.questions[0].id,
	).Scan(&heading)
	if err != nil {
		t.Fatalf("insert evidence quote without heading: %v", err)
	}

	if heading == nil {
		t.Fatalf("heading = NULL, want %q", "")
	}
	if *heading != "" {
		t.Errorf("heading = %q, want %q", *heading, "")
	}
}

// assertConstraint は、行を入れたときのエラーが、狙った制約に断られたものかを確かめる。
// wantConstraint が空文字のときは、断られずに入ったこと（err が nil）を確かめる。
// wantCode は PostgreSQL のエラーコード。制約の名前と合わせて見るのは、別の理由で落ちたのを見逃さないため。
func assertConstraint(t *testing.T, err error, wantCode, wantConstraint string) {
	t.Helper()

	// 入るはずのケース
	if wantConstraint == "" {
		if err != nil {
			t.Errorf("insert: %v, want no error", err)
		}
		return
	}

	// 断られるはずのケース
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		// err が nil なら、断られるはずの行が入ってしまっている
		t.Fatalf("insert error = %v, want violation of %s", err, wantConstraint)
	}
	if pgErr.Code != wantCode || pgErr.ConstraintName != wantConstraint {
		t.Errorf("insert error: %v (code %s, constraint %s), want code %s, constraint %s",
			err, pgErr.Code, pgErr.ConstraintName, wantCode, wantConstraint)
	}
}
