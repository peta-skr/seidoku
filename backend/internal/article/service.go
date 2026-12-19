package article

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

// ErrNotFound は、渡された ID の記事が DB にないときに、Get が返すエラー。
var ErrNotFound = errors.New("article: not found")

// Service は、記事についての一連の処理をまとめる。
// 起動してから変わらないもの（DB の接続と取得の設定）を持ち、URL のように毎回変わるものはメソッドの引数で受け取る。
type Service struct {
	pool    *pgxpool.Pool
	fetcher *Fetcher
}

// NewService は、pool と fetcher を使う Service を返す。
func NewService(pool *pgxpool.Pool, fetcher *Fetcher) *Service {
	return &Service{
		pool:    pool,
		fetcher: fetcher,
	}
}

// RegisterByURL は、rawURL の記事を登録して返す。もう登録してある記事なら、取得や登録をせずにその記事を返す。
// 流れは docs/data-model.md の「記事を指す URL」に書いてある。
//
// 返すエラーは、呼ぶ側が次のように見分けられる。
//   - rawURL を整えられない：errors.Is(err, urlnorm.ErrInvalidURL)
//   - 取得に失敗した：errors.As で *FetchError を取り出す
//   - ctx がキャンセルされた：errors.Is(err, context.Canceled)
func (s *Service) RegisterByURL(ctx context.Context, rawURL string) (Article, error) {
	// 入力の URL を整える
	inputURL, err := urlnorm.Normalize(rawURL)
	if err != nil {
		return Article{}, err
	}

	// もう登録してある URL なら、取得せずにその記事を返す
	registered, err := db.New(s.pool).GetRegisteredArticle(ctx, inputURL)
	if err == nil {
		return newArticle(registered.ID, registered.Title, registered.SourceUrl, registered.QuestionsGeneratedAt, registered.QuestionsFailureReason), nil
	}
	// 見つからない（pgx.ErrNoRows）ときだけ先へ進む。ほかのエラーは DB の失敗なので返す
	if !errors.Is(err, pgx.ErrNoRows) {
		return Article{}, err
	}

	// 取得には、整える前の URL を使う。利用者が実際に開けた URL のため
	fetched, err := s.fetcher.Fetch(ctx, rawURL)
	if err != nil {
		return Article{}, err
	}

	// 取得したときの URL を整える。整えられないときは、エラーにせず、整える前の値のまま登録する
	finalURL, err := urlnorm.Normalize(fetched.FinalURL)
	if err != nil {
		finalURL = fetched.FinalURL
	}

	// 記事と入力 URL を、なければ入れる。final_url で前からある記事に当たったときや、
	// 取得している間に同じ URL が登録されたときは、register が前からある記事を返す
	// 元の記事を開くための URL には、取得したときの URL を整える前のまま入れる。
	// 実際に本文が返ってきた URL なので、利用者も開ける
	return register(ctx, s.pool, registerParam{
		URL:       inputURL,
		FinalURL:  finalURL,
		SourceURL: fetched.FinalURL,
		Title:     fetched.Title,
		Content:   fetched.Content,
	})
}

// Get は、id の記事を返す。
// 記事が DB にないときは、ErrNotFound を返す（errors.Is で見分ける）。
// id が UUID として読めないときも、そういう記事は DB にないので、ErrNotFound を返す。
func (s *Service) Get(ctx context.Context, id string) (Article, error) {
	var articleID pgtype.UUID
	if err := articleID.Scan(id); err != nil {
		return Article{}, fmt.Errorf("%w: %q", ErrNotFound, id)
	}

	found, err := db.New(s.pool).GetArticle(ctx, articleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Article{}, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return Article{}, err
	}

	return newArticle(found.ID, found.Title, found.SourceUrl, found.QuestionsGeneratedAt, found.QuestionsFailureReason), nil
}
