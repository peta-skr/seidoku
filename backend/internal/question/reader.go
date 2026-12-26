package question

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// ArticleQuestion は、記事に保存してある問い1つ。
// 読む前に見せる分だけを持つ。要点と根拠は、答えになるので持たない。
type ArticleQuestion struct {
	ID   string
	Body string
}

// QuestionKeyPoints は、問い1つぶんの、模範解答の要点と根拠。
// 問いの文は持たない。どの問いのものかは、QuestionID で ArticleQuestion と突き合わせる。
type QuestionKeyPoints struct {
	QuestionID string
	KeyPoints  []KeyPoint
}

// KeyPoint は、模範解答の要点1つと、それを支える根拠の引用。
// 1つの引用が2つの要点を支えるときは、両方の要点に同じ引用が入る。
type KeyPoint struct {
	Body     string
	Evidence []EvidenceQuote
}

// EvidenceQuote は、根拠の引用1つ。どの要点を支えるかは、KeyPoint の中に入れることで表す。
type EvidenceQuote struct {
	Quote   string // 本文からの引用
	Heading string // 引用がある位置の見出し。見出しのない位置の引用では空文字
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
	id, err := parseArticleID(articleID)
	if err != nil {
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

// ListKeyPointsByArticle は、articleID の記事の全部の問いについて、要点と根拠を返す。
// 問いも、問いの中の要点も、順番の番号（position）の順に並べる。引用の並びには、意味がない。
//
// 問いがない記事では、ListByArticle と同じく、空の配列を返す。記事があるかは、呼ぶ側が先に確かめる。
func (r *Reader) ListKeyPointsByArticle(ctx context.Context, articleID string) ([]QuestionKeyPoints, error) {
	questions := []QuestionKeyPoints{}

	// UUID として読めない ID の記事は DB にないので、要点もない
	id, err := parseArticleID(articleID)
	if err != nil {
		return questions, nil
	}

	rows, err := db.New(r.pool).ListKeyPointsByArticle(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list key points of article %s: %w", articleID, err)
	}

	// 1行が「要点1つと、引用1つ」なので、問い → 要点 → 引用の入れ子に組み直す。
	// 同じ問いの行、同じ要点の行は続けて並んでいるので、前の行と ID が変わったところで、新しい入れ物を足す
	for i, row := range rows {
		if i == 0 || row.QuestionID != rows[i-1].QuestionID {
			questions = append(questions, QuestionKeyPoints{QuestionID: row.QuestionID.String()})
		}
		question := &questions[len(questions)-1]

		if i == 0 || row.KeyPointID != rows[i-1].KeyPointID {
			question.KeyPoints = append(question.KeyPoints, KeyPoint{Body: row.Body})
		}
		keyPoint := &question.KeyPoints[len(question.KeyPoints)-1]

		keyPoint.Evidence = append(keyPoint.Evidence, EvidenceQuote{Quote: row.Quote, Heading: row.Heading})
	}

	return questions, nil
}
