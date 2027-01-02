package article

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/admin"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

// ErrNotFound は、渡された ID の記事が DB にないときに、Get が返すエラー。
var ErrNotFound = errors.New("article: not found")

// questionMaker は、登録した記事の問いを作る係。実物は question.Maker で、main.go が渡す。
// article が question を import しなくて済むように、使うメソッドだけをここに書く。
type questionMaker interface {
	Make(ctx context.Context, userID, articleID, title, content string) error
}

// callLimiter は、LLM を呼ぶ回数の上限を見る係。実物は quota.Limiter で、main.go が渡す。
type callLimiter interface {
	// Check は、userID の利用者が今 LLM を呼べるかを確かめる。上限に達していたら、エラーを返す。回数は数えない
	Check(ctx context.Context, userID string) error
}

// Service は、記事についての一連の処理をまとめる。
// 起動してから変わらないもの（DB の接続、取得の設定、問いを作る係、回数の上限を見る係、運営者を見分ける係）を持ち、URL のように毎回変わるものはメソッドの引数で受け取る。
type Service struct {
	pool    *pgxpool.Pool
	fetcher *Fetcher
	maker   questionMaker
	limiter callLimiter
	admin   admin.Checker
	// isArticlePage は、だれでも登録できるページなら true を返す。NewService が、同じ名前の関数を入れる。
	// テストでは、手元に立てたサーバーの URL も通すものに差し替える
	isArticlePage func(*url.URL) bool
}

// NewService は、pool、fetcher、maker、limiter、admin を使う Service を返す。
func NewService(pool *pgxpool.Pool, fetcher *Fetcher, maker questionMaker, limiter callLimiter, admin admin.Checker) *Service {
	return &Service{
		pool:          pool,
		fetcher:       fetcher,
		maker:         maker,
		limiter:       limiter,
		admin:         admin,
		isArticlePage: isArticlePage,
	}
}

// RegisterByURL は、rawURL の記事を登録し、問いを作って、その記事を返す。もう登録してある記事なら、取得や登録をせずにその記事を返す。
// 流れは docs/data-model.md の「記事を指す URL」に書いてある。
// LLM を呼んだときは、userID の利用者の1回として数える。もう問いがある記事なら、呼ばないので、上限に達した人にも返す。
//
// 登録できるのは、決まったサイトの記事のページだけ（page.go の articlePages）。運営者は、どのページでも登録できる。
// もう問いがある記事は、どのサイトのものでも、だれにでも返す。
//
// 返すエラーは、呼ぶ側が次のように見分けられる。
//   - rawURL を整えられない：errors.Is(err, urlnorm.ErrInvalidURL)
//   - 登録できるページではない（転送で着いた先も含む）：errors.Is(err, ErrPageNotAllowed)
//   - 回数の上限に達していた：上限を見る係のエラーを、そのまま返す
//   - 取得に失敗した：errors.As で *FetchError を取り出す
//   - 問いを作れず、記事に理由も残していない：問いを作る係のエラーを、そのまま返す。記事は登録したまま残る
func (s *Service) RegisterByURL(ctx context.Context, userID, rawURL string) (Article, error) {
	// 利用者が途中でタブを閉じても、取得から保存までを最後まで走らせる。
	// 取得と生成の時間切れは、それぞれの部品が自分でかけているので、切り離しても効く
	ctx = context.WithoutCancel(ctx)

	// 入力の URL を整える
	inputURL, err := urlnorm.Normalize(rawURL)
	if err != nil {
		return Article{}, err
	}

	// もう登録してある URL なら、取得せずにその記事を返す
	_, err = db.New(s.pool).GetRegisteredArticle(ctx, inputURL)
	if err == nil {
		return s.ensureQuestions(ctx, userID, inputURL)
	}
	// 見つからない（pgx.ErrNoRows）ときだけ先へ進む。ほかのエラーは DB の失敗なので返す
	if !errors.Is(err, pgx.ErrNoRows) {
		return Article{}, err
	}

	// 登録できないページは、回数の上限より先に断る。明日になっても登録できないのに、1日の文を出さないため。
	// 確かめるのは、実際に取りに行く、整える前の URL
	if err := s.checkPage(ctx, userID, rawURL); err != nil {
		return Article{}, err
	}

	// 上限に達した人の分は、記事を取りに行く前に断る。取っても、問いを作れないため
	if err := s.limiter.Check(ctx, userID); err != nil {
		return Article{}, err
	}

	// 取得には、整える前の URL を使う。利用者が実際に開けた URL のため
	// 転送されるたびに、着く先も登録できるページかを、つなぐ前に確かめる
	fetched, err := s.fetcher.Fetch(ctx, rawURL, func(next *url.URL) error {
		return s.checkPage(ctx, userID, next.String())
	})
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
	//
	// 元の記事を開くための URL には、取得したときの URL を整える前のまま入れる。
	// 実際に本文が返ってきた URL なので、利用者も開ける
	_, err = register(ctx, s.pool, registerParam{
		URL:       inputURL,
		FinalURL:  finalURL,
		SourceURL: fetched.FinalURL,
		Title:     fetched.Title,
		Content:   fetched.Content,
	})
	if err != nil {
		return Article{}, err
	}

	return s.ensureQuestions(ctx, userID, inputURL)
}

// ensureQuestions は、inputURL が指す記事に、問いを作った日時がなければ、問いを作り、その記事を返す。
// 日時がもうあれば、何も作らずに、その記事を返す。
// inputURL は整えたあとの値で、もう登録してあるものを渡す。
func (s *Service) ensureQuestions(ctx context.Context, userID, inputURL string) (Article, error) {
	registered, err := db.New(s.pool).GetRegisteredArticle(ctx, inputURL)
	if err != nil {
		return Article{}, err
	}

	// 日時があれば、問いを作れたか、作れなかった理由が残っているか。どちらも、もう作らない
	if registered.QuestionsGeneratedAt.Valid {
		return newArticle(registered.ID, registered.Title, registered.SourceUrl, registered.QuestionsGeneratedAt, registered.QuestionsFailureReason), nil
	}

	// 運営者が登録して、まだ問いがない記事に、ほかの人が当たることがある。
	// 決まったサイトの記事でなければ、ほかの人の登録では LLM を呼ばない
	if err := s.checkPage(ctx, userID, registered.SourceUrl); err != nil {
		return Article{}, err
	}

	// 渡すのは、取得した本文ではなく、DB にある本文。引用が、DB の本文とずれないようにするため。
	// 作れなかった理由を記事に残したときも、nil が返る
	if err := s.maker.Make(ctx, userID, registered.ID.String(), registered.Title, registered.Content); err != nil {
		return Article{}, err
	}

	// 問いを作った日時と、作れなかった理由は、Make が DB に入れる。registered は入る前の値なので、読み直す
	registered, err = db.New(s.pool).GetRegisteredArticle(ctx, inputURL)
	if err != nil {
		return Article{}, err
	}

	return newArticle(registered.ID, registered.Title, registered.SourceUrl, registered.QuestionsGeneratedAt, registered.QuestionsFailureReason), nil
}

// checkPage は、userID の利用者が、rawURL のページを登録してよいかを確かめる。だめなら ErrPageNotAllowed を返す。
// 運営者かどうかを DB で確かめられなかったときは、それとは別のエラーを返す。
func (s *Service) checkPage(ctx context.Context, userID, rawURL string) error {
	page, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("check page: %w", err)
	}
	// 運営者かを DB に聞くのは、ほかの人なら断るページのときだけ
	if s.isArticlePage(page) {
		return nil
	}

	var user pgtype.UUID
	if err := user.Scan(userID); err != nil {
		return fmt.Errorf("check page: %w", err)
	}
	isAdmin, err := s.admin.IsAdmin(ctx, db.New(s.pool), user)
	if err != nil {
		return fmt.Errorf("check page: %w", err)
	}
	if !isAdmin {
		return fmt.Errorf("%w: %s", ErrPageNotAllowed, page.Redacted())
	}
	return nil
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

// ListItem は、記事の一覧に出す記事1つ。題と、どこの記事か、どのくらいの量かが、開く前に分かる分だけを持つ。
type ListItem struct {
	ID    string
	Title string
	// SourceURL は、元の記事を開くための URL。Article の SourceURL と同じ値
	SourceURL string
	// QuestionCount は、記事の問いの数。一覧に出るのは問いがある記事だけなので、1以上になる
	QuestionCount int
	// Genre は、記事のジャンル（「Go」「データベース」など）。まだ付いていない記事では空文字
	Genre string
}

// List は、問いがある記事を、新しく登録した順に返す。
// 問いがない記事（まだ作っていない、作れなかった）は、開いても答えられないので、返さない。
//
// 返す記事が1つもないときは、空の配列を返す。nil にはしない。JSON にしたときに、null ではなく [] になるようにするため。
func (s *Service) List(ctx context.Context) ([]ListItem, error) {
	rows, err := db.New(s.pool).ListArticlesWithQuestions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list articles: %w", err)
	}

	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, ListItem{
			ID:            row.ID.String(),
			Title:         row.Title,
			SourceURL:     row.SourceUrl,
			QuestionCount: int(row.QuestionCount),
			Genre:         row.Genre.String, // NULL のときは空文字になる
		})
	}

	return items, nil
}
