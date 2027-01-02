package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// サブテストの名前の先頭の番号は、Issue #29 のテストケースの一覧の番号。

// insertAnswer は、答えの行を1つ入れる。断られるのが正しいケースがあるので、エラーはそのまま返す。
func insertAnswer(ctx context.Context, pool *pgxpool.Pool, userID, questionID pgtype.UUID, answer string, gaveUp bool) error {
	_, err := pool.Exec(ctx,
		"INSERT INTO question_answers (user_id, question_id, answer, gave_up) VALUES ($1, $2, $3, $4)",
		userID, questionID, answer, gaveUp)
	return err
}

// insertTestUser は、利用者を1人入れて、その ID を返す。
func insertTestUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()

	var id pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO users (github_id, github_login) SELECT coalesce(max(github_id), 0) + 1, 'test' FROM users RETURNING id").Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

// assertRejected は、err が、PostgreSQL の code のエラーで、断った制約が constraint であることを確かめる。
func assertRejected(t *testing.T, err error, code, constraint string) {
	t.Helper()

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v, want violation of %s", err, constraint)
	}
	if pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("error = %v (constraint %q), want code %s of %s", err, pgErr.ConstraintName, code, constraint)
	}
}

// 12 要点を見て終えていない行だけ、空の答えが断られることを確かめる。
func TestQuestionAnswersRequiresAnswer(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)

	tests := []struct {
		name   string
		answer string
		gaveUp bool
		want   bool // 入るなら true
	}{
		{"見ていない、文がある", "答え", false, true},
		{"見ていない、空", "", false, false},
		{"見ていない、空白だけ", " \t\r\n　", false, false}, // 最後は全角の空白
		{"見て終えた、書きかけ", "書きか", true, true},
		{"見て終えた、空", "", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 利用者と問いの組みがぶつからないように、毎回別の利用者で入れる
			err := insertAnswer(ctx, pool, insertTestUser(t, ctx, pool), a.questions[0].id, tt.answer, tt.gaveUp)
			if tt.want {
				if err != nil {
					t.Errorf("insert answer: %v", err)
				}
				return
			}
			assertRejected(t, err, "23514", "question_answers_answer_required_check")
		})
	}
}

// 13 同じ利用者と問いの組みの行は、1つしか入らないことを確かめる。
func TestQuestionAnswersUnique(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)
	user := insertTestUser(t, ctx, pool)

	if err := insertAnswer(ctx, pool, user, a.questions[0].id, "1つ目", false); err != nil {
		t.Fatalf("insert first answer: %v", err)
	}
	err := insertAnswer(ctx, pool, user, a.questions[0].id, "2つ目", false)
	assertRejected(t, err, "23505", "question_answers_user_id_question_id_key")

	// 問いか利用者のどちらかが違えば、入る
	if err := insertAnswer(ctx, pool, user, a.questions[1].id, "別の問い", false); err != nil {
		t.Errorf("insert answer to another question: %v", err)
	}
	if err := insertAnswer(ctx, pool, insertTestUser(t, ctx, pool), a.questions[0].id, "別の人", false); err != nil {
		t.Errorf("insert answer by another user: %v", err)
	}
}

// 14 答えがある問いは消せないことを確かめる。その問いがある記事を消そうとしても、断られる。
func TestDeleteAnsweredQuestionIsRejected(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)
	if err := insertAnswer(ctx, pool, insertTestUser(t, ctx, pool), a.questions[0].id, "答え", false); err != nil {
		t.Fatalf("insert answer: %v", err)
	}

	const constraint = "question_answers_question_id_fkey"
	_, err := pool.Exec(ctx, "DELETE FROM questions WHERE id = $1", a.questions[0].id)
	assertRejected(t, err, "23503", constraint)
	_, err = pool.Exec(ctx, "DELETE FROM articles WHERE id = $1", a.id)
	assertRejected(t, err, "23503", constraint)

	if got := countRows(t, ctx, pool, "question_answers", "question_id", a.questions[0].id); got != 1 {
		t.Errorf("answers = %d, want 1", got)
	}
	// 答えのない問いは、消せる
	if _, err := pool.Exec(ctx, "DELETE FROM questions WHERE id = $1", a.questions[1].id); err != nil {
		t.Errorf("delete question without answers: %v", err)
	}
}

// 15 利用者を消すと、その人の答えだけが一緒に消えることを確かめる。
func TestDeleteUserCascadesToAnswers(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	a := insertArticleWithQuestions(t, ctx, pool, articleWithQuestionsA)
	user, other := insertTestUser(t, ctx, pool), insertTestUser(t, ctx, pool)
	for _, id := range []pgtype.UUID{user, other} {
		if err := insertAnswer(ctx, pool, id, a.questions[0].id, "答え", false); err != nil {
			t.Fatalf("insert answer: %v", err)
		}
	}

	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", user); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	if got := countRows(t, ctx, pool, "question_answers", "user_id", user); got != 0 {
		t.Errorf("answers of deleted user = %d, want 0", got)
	}
	if got := countRows(t, ctx, pool, "question_answers", "user_id", other); got != 1 {
		t.Errorf("answers of other user = %d, want 1", got)
	}
}
