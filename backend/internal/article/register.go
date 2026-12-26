package article

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// Article は、登録してある記事。DB の型（pgtype）を外に出さないように、Go のふつうの型に詰め直してある。
// 本文は持たない。記事の本文は、画面に出さないため。
type Article struct {
	ID    string
	Title string
	// SourceURL は、元の記事を開くための URL。取得したときの URL を、整える前のまま持つ
	SourceURL string
	// QuestionsGeneratedAt は、問いを作った日時。まだ作っていなければ nil
	QuestionsGeneratedAt *time.Time
	// QuestionsFailureReason は、問いを作れなかった理由。作れなかった記事でなければ空文字
	QuestionsFailureReason string
}

// registerParam は、register に渡す記事。URL と FinalURL は、整えたあとの値を入れる。
// 本文のハッシュは持たない。register が Content から作るので、本文と食い違わない。
type registerParam struct {
	URL       string // 入力された URL
	FinalURL  string // 取得したときの URL（転送されたときは、転送先）
	SourceURL string // 取得したときの URL の、整える前の値
	Title     string
	Content   string
}

// register は、記事と、入力 URL から記事への対応を、なければ入れる。返すのは、入力 URL が指す記事。
//
//   - 記事も入力 URL もまだないとき：両方を入れて、その記事を返す
//   - 記事（final_url）がもうあるとき：記事は入れず、入力 URL だけをその記事に足して、その記事を返す
//   - 入力 URL がもうあるとき：何も入れず、入力 URL が前から指している記事を返す
//
// 同じ URL がほぼ同時に2回登録されても、あとの呼び出しはエラーにならず、先に入った記事を返す。
// URL と FinalURL は、整えたあとの値を渡す。
// SourceURL は、取得したときの URL を、整える前のまま渡す。利用者が元の記事を開くのに使う。
// 記事がもうあるときは、先に入っている SourceURL を残す。
func register(ctx context.Context, pool *pgxpool.Pool, param registerParam) (Article, error) {

	// contentのハッシュ値を作成
	hash := sha256.Sum256([]byte(param.Content))
	contentHash := fmt.Sprintf("%x", hash)

	// トランザクション開始
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Article{}, err
	}
	// コミットしないで return すると、ここで取り消される。コミットのあとに呼ばれたときは何もしない
	defer tx.Rollback(ctx)

	q := db.New(pool).WithTx(tx)

	// 記事を入れる。final_url が同じ記事がもうあれば、何も入らない
	insertArticleParams := db.InsertArticleParams{
		FinalUrl:    param.FinalURL,
		SourceUrl:   param.SourceURL,
		Title:       param.Title,
		Content:     param.Content,
		ContentHash: contentHash,
	}
	err = q.InsertArticle(ctx, insertArticleParams)
	if err != nil {
		return Article{}, err
	}

	// 今入れた記事でも、前からあった記事でも、final_url で引ける
	found, err := q.GetArticleByFinalURL(ctx, param.FinalURL)
	if err != nil {
		return Article{}, err
	}

	// 入力 URL を入れる。もうあれば、何も入らない
	insertArticleURLParams := db.InsertArticleURLParams{
		Url:       param.URL,
		ArticleID: found.ID,
	}
	inserted, err := q.InsertArticleURL(ctx, insertArticleURLParams)
	if err != nil {
		return Article{}, err
	}

	if inserted == 0 {
		// 入力 URL はもう登録してある。前から指している記事を返す。
		// コミットしないので、上で記事を入れていても取り消される（どの URL からも指されない記事を残さない）
		registered, err := q.GetRegisteredArticle(ctx, param.URL)
		if err != nil {
			return Article{}, err
		}
		return newArticle(registered.ID, registered.Title, registered.SourceUrl, registered.QuestionsGeneratedAt, registered.QuestionsFailureReason), nil
	}

	// コミット処理
	err = tx.Commit(ctx)
	if err != nil {
		return Article{}, err
	}

	return newArticle(found.ID, found.Title, found.SourceUrl, found.QuestionsGeneratedAt, found.QuestionsFailureReason), nil
}

// newArticle は、DB から引いた記事の列を Article に詰め直す。
// sqlc はクエリごとに別の Row 型を作るので、型ではなく列の値を受け取る。
func newArticle(id pgtype.UUID, title string, sourceURL string, questionsGeneratedAt pgtype.Timestamptz, questionsFailureReason pgtype.Text) Article {
	// NULL（まだ問いを作っていない）は nil にする
	var generatedAt *time.Time
	if questionsGeneratedAt.Valid {
		generatedAt = &questionsGeneratedAt.Time
	}

	return Article{
		ID:                   id.String(),
		Title:                title,
		SourceURL:            sourceURL,
		QuestionsGeneratedAt: generatedAt,
		// NULL（失敗していない）は Valid が false で、String は空文字になっている
		QuestionsFailureReason: questionsFailureReason.String,
	}
}
