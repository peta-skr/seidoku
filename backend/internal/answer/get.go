package answer

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// Record は、利用者1人が記事1本を読み終えたときの記録。
type Record struct {
	FinishedAt *time.Time // 読み終えた日時。まだ読み終えていなければ nil
	Answers    []Answer   // 問いごとに書いた答え。記事の中での問いの順に並ぶ
}

// Get は、userID の利用者が articleID の記事を読み終えたときの記録を返す。
//
// まだ読み終えていない記事では、FinishedAt が nil、Answers が空の Record を返す。
// Answers は nil にしない。JSON にしたときに、null ではなく [] になるようにするため。
//
// 記事がないときは、ErrArticleNotFound を返す（errors.Is で見分ける）。
func (s *Service) Get(ctx context.Context, userID, articleID string) (Record, error) {
	var user pgtype.UUID
	if err := user.Scan(userID); err != nil {
		return Record{}, fmt.Errorf("get answers: parse user ID %q: %w", userID, err)
	}

	// UUID として読めない ID の記事は、DB にない
	var article pgtype.UUID
	if err := article.Scan(articleID); err != nil {
		return Record{}, fmt.Errorf("get answers: %w: %q", ErrArticleNotFound, articleID)
	}

	// 答えの行だけを見ると、まだ読み終えていない記事と、記事がないときが、どちらも0行になる。先に分ける
	q := db.New(s.pool)
	exists, err := q.ArticleExists(ctx, article)
	if err != nil {
		return Record{}, fmt.Errorf("get answers: %w", err)
	}
	if !exists {
		return Record{}, fmt.Errorf("get answers: %w: %s", ErrArticleNotFound, articleID)
	}

	rows, err := q.ListAnswersByArticle(ctx, db.ListAnswersByArticleParams{UserID: user, ArticleID: article})
	if err != nil {
		return Record{}, fmt.Errorf("get answers: %w", err)
	}

	record := Record{Answers: make([]Answer, 0, len(rows))}
	for _, row := range rows {
		// 1つのトランザクションで入れるので、日時はどの行も同じ。どれを使ってもよい
		record.FinishedAt = &row.FinishedAt.Time
		record.Answers = append(record.Answers, Answer{
			QuestionID: row.QuestionID.String(),
			Text:       row.Answer,
			GaveUp:     row.GaveUp,
		})
	}
	return record, nil
}
