package article

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

type Article struct {
	ID                     string
	Title                  string
	QuestionsGeneratedAt   *time.Time
	QuestionsFailureReason string
}

type RegisterParam struct {
	URL      string
	FinalURL string
	Title    string
	Content  string
}

func Register(ctx context.Context, pool *pgxpool.Pool, param RegisterParam) (Article, error) {

	// contentのハッシュ値を作成
	hash := sha256.Sum256([]byte(param.Content))
	contentHash := fmt.Sprintf("%x", hash)

	// トランザクション開始
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Article{}, err
	}
	defer tx.Rollback(ctx)

	q := db.New(pool).WithTx(tx)

	// 登録処理
	insertArticleParams := db.InsertArticleParams{
		FinalUrl:    param.FinalURL,
		Title:       param.Title,
		Content:     param.Content,
		ContentHash: contentHash,
	}
	result, err := q.InsertArticle(ctx, insertArticleParams)
	if err != nil {
		return Article{}, err
	}

	insertArticleURLParams := db.InsertArticleURLParams{
		Url:       param.URL,
		ArticleID: result.ID,
	}

	err = q.InsertArticleURL(ctx, insertArticleURLParams)
	if err != nil {
		return Article{}, err
	}

	// コミット処理
	err = tx.Commit(ctx)
	if err != nil {
		return Article{}, err
	}

	var generatedAt *time.Time

	if result.QuestionsGeneratedAt.Valid {
		generatedAt = &result.QuestionsGeneratedAt.Time
	}

	article := Article{
		ID:                     result.ID.String(),
		Title:                  result.Title,
		QuestionsGeneratedAt:   generatedAt,
		QuestionsFailureReason: result.QuestionsFailureReason.String,
	}

	return article, nil

}
