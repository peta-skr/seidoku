package question

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// ArticleQuestion は、記事に保存してある問い1つ。
// 読む前に見せる分だけを持つ。要点と根拠は、答えになるので持たない。
type ArticleQuestion struct {
	ID   string
	Body string
}

// Reader は、保存してある問いを DB から読む。
type Reader struct {
	pool *pgxpool.Pool
}

// NewReader は、pool を使う Reader を返す。
func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{
		pool: pool,
	}
}

// ListByArticle は、articleID の記事の問いを、記事の中での順番（position）の順に返す。
//
// 問いがない記事では、空の配列を返す。まだ問いを作っていない記事も、問いを作れなかった記事も、
// 記事そのものが DB にないときも、同じになる。記事があるかは、呼ぶ側が先に確かめる。
// 返す配列は nil にしない。JSON にしたときに、null ではなく [] になるようにするため。
func (r *Reader) ListByArticle(ctx context.Context, articleID string) ([]ArticleQuestion, error) {
	questions := []ArticleQuestion{}

	// UUID として読めない ID の記事は DB にないので、問いもない
	var id pgtype.UUID
	if err := id.Scan(articleID); err != nil {
		return questions, nil
	}

	rows, err := db.New(r.pool).ListQuestionsByArticle(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list questions of article %s: %w", articleID, err)
	}

	for _, row := range rows {
		questions = append(questions, ArticleQuestion{
			ID:   row.ID.String(),
			Body: row.Body,
		})
	}

	return questions, nil
}
