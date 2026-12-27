// Package answer は、利用者が読みながら書いた答えを記録し、読み出す。
//
// 記事と問いは全員で共有するデータで、internal/article と internal/question が扱う。
// 答えは人ごとのデータなので、パッケージを分けている。
package answer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// Finish が、渡された値を断るときに返すエラー。errors.Is で見分ける。
var (
	// ErrArticleNotFound は、渡された ID の記事が DB にない。
	ErrArticleNotFound = errors.New("answer: article not found")
	// ErrQuestionsMismatch は、答えの問いが、記事の問いとぴったり同じでない。答えが0個のときも、これになる。
	ErrQuestionsMismatch = errors.New("answer: questions do not match the article")
	// ErrEmptyAnswer は、要点を見て終えていない問いの答えが、空か空白だけ。
	ErrEmptyAnswer = errors.New("answer: empty answer")
)

// Answer は、問い1つに書いた答え。
type Answer struct {
	QuestionID string
	Text       string // 書いた答え。GaveUp が true なら、書きかけや空でもよい
	GaveUp     bool   // 答えが見つからず、要点を見て終えたか
}

// Service は、答えについての処理をまとめる。
type Service struct {
	pool *pgxpool.Pool
}

// NewService は、pool を使う Service を返す。
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		pool: pool,
	}
}

// Finish は、userID の利用者が articleID の記事を読み終えたことを、問いごとの答えと一緒に記録する。
// answers には、その記事の全部の問いの答えを1つずつ入れる。並び順は問わない。
// 全部を1つのトランザクションで入れるので、一部の問いの答えだけが残ることはない。
//
// その利用者がもう読み終えている記事では、何も変えずに nil を返す。先の記録を残すため。
//
// 次のときはエラーを返し、何も入れない。
//   - 記事がない：ErrArticleNotFound
//   - 答えの問いが、記事の問いとぴったり同じでない、答えが0個：ErrQuestionsMismatch
//   - 要点を見て終えていないのに、答えが空か空白だけ：ErrEmptyAnswer
func (s *Service) Finish(ctx context.Context, userID, articleID string, answers []Answer) error {
	var user pgtype.UUID
	if err := user.Scan(userID); err != nil {
		return fmt.Errorf("finish article: parse user ID %q: %w", userID, err)
	}

	rows, err := s.answerRows(ctx, user, articleID, answers)
	if err != nil {
		return fmt.Errorf("finish article: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("finish article: %w", err)
	}
	// コミットしないで return すると、ここで取り消される。コミットのあとに呼ばれたときは何もしない
	defer tx.Rollback(ctx)

	q := db.New(tx)
	for _, row := range rows {
		if err := q.InsertQuestionAnswer(ctx, row); err != nil {
			return fmt.Errorf("finish article: insert answer: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("finish article: %w", err)
	}
	return nil
}

// answerRows は、answers が記事の問いと合うかを確かめて、DB に入れる行にする。
//
// 行は、渡された順ではなく、記事の中での問いの順に並べる。同じ「終える」が同時に2つ来たとき、
// 入れる順が違うと、互いに相手の行を待って止まる（デッドロック）ため、いつも同じ順にそろえる。
func (s *Service) answerRows(ctx context.Context, user pgtype.UUID, articleID string, answers []Answer) ([]db.InsertQuestionAnswerParams, error) {
	// UUID として読めない ID の記事は、DB にない
	var article pgtype.UUID
	if err := article.Scan(articleID); err != nil {
		return nil, fmt.Errorf("%w: %q", ErrArticleNotFound, articleID)
	}

	q := db.New(s.pool)
	exists, err := q.ArticleExists(ctx, article)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrArticleNotFound, articleID)
	}

	questions, err := q.ListQuestionsByArticle(ctx, article)
	if err != nil {
		return nil, err
	}

	// 問いがない記事に0個の答えが来ると、下の「数が同じ」を通ってしまうので、先に断る
	if len(answers) == 0 {
		return nil, fmt.Errorf("%w: no answers", ErrQuestionsMismatch)
	}
	if len(answers) != len(questions) {
		return nil, fmt.Errorf("%w: got %d answers, want %d", ErrQuestionsMismatch, len(answers), len(questions))
	}

	// 問いの ID から答えを引けるようにする。pgtype.UUID は == で比べられるので、map のキーにできる
	byQuestion := make(map[pgtype.UUID]Answer, len(answers))
	for _, a := range answers {
		var id pgtype.UUID
		if err := id.Scan(a.QuestionID); err != nil {
			return nil, fmt.Errorf("%w: question ID %q", ErrQuestionsMismatch, a.QuestionID)
		}
		byQuestion[id] = a
	}

	// 答えと問いの数は同じなので、どの問いにも答えがあれば、ぴったり同じになる。
	// 同じ問いが2回あるか、別の記事の問いが混ざっていれば、答えのない問いが必ず出る
	rows := make([]db.InsertQuestionAnswerParams, 0, len(questions))
	for _, question := range questions {
		a, ok := byQuestion[question.ID]
		if !ok {
			return nil, fmt.Errorf("%w: no answer for question %s", ErrQuestionsMismatch, question.ID)
		}
		if !a.GaveUp && strings.TrimSpace(a.Text) == "" {
			return nil, fmt.Errorf("%w: question %s", ErrEmptyAnswer, question.ID)
		}
		rows = append(rows, db.InsertQuestionAnswerParams{
			UserID:     user,
			QuestionID: question.ID,
			Answer:     a.Text,
			GaveUp:     a.GaveUp,
		})
	}
	return rows, nil
}
