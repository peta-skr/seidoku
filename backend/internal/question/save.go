package question

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
)

// 保存の関数が返すエラー。どれも、呼ぶ側のコードの間違いで起きる。
var (
	// errArticleNotFound は、渡された ID の記事が DB にない。
	errArticleNotFound = errors.New("article not found")
	// errTooFewQuestions は、渡された問いが minQuestions に届かない。
	errTooFewQuestions = errors.New("too few questions")
	// errEmptyFailureReason は、渡された理由が空文字か空白だけ。
	errEmptyFailureReason = errors.New("empty failure reason")
	// errSupportsOutOfRange は、引用の Supports が、その問いの要点にない番号を指している。
	errSupportsOutOfRange = errors.New("supports out of range")
)

// SaveQuestions は、検証を通った問いを、articleID の記事の問いとして保存する。
// 問い、要点、根拠の引用、引用と要点の結び付きを入れ、記事に「問いを作った日時」とジャンルを入れる。
// 全部を1つのトランザクションで行い、途中で失敗したら何も残さない。
//
// questions の並びが問いの順番になる。順番の番号（position）は、前から 1、2、3 と振る。
// genre は記事のジャンル。空文字なら、ジャンルなし（NULL）で保存する。一覧にある値かは、ここでは確かめない。
//
// 記事に「問いを作った日時」がもう入っているときは、何も入れずに nil を返す。
// 先に保存した問いや、先に残した「作れなかった理由」を、あとから来た保存で書き換えないため。
//
// 次のときはエラーを返し、何も入れない。
//   - questions が2問に届かない（作れなかった記事は、SaveFailureReason で理由を残す）
//   - articleID の記事がない
func SaveQuestions(ctx context.Context, pool *pgxpool.Pool, articleID string, questions []VerifiedQuestion, genre string) error {
	if len(questions) < minQuestions {
		return fmt.Errorf("save questions: %w: got %d, want at least %d", errTooFewQuestions, len(questions), minQuestions)
	}

	id, err := parseArticleID(articleID)
	if err != nil {
		return fmt.Errorf("save questions: %w", err)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("save questions: %w", err)
	}
	// コミットしないで return すると、ここで取り消される。コミットのあとに呼ばれたときは何もしない
	defer tx.Rollback(ctx)

	q := db.New(pool).WithTx(tx)

	// 最初に、記事に日時を入れる。入らなければ、この記事にはもう結果があるので、問いを入れずに終わる。
	// 問いを入れる前に行うのは、同時に来たもう片方を、ここで待たせるため
	marked, err := markGenerated(ctx, q, db.MarkQuestionsGeneratedParams{
		ID:    id,
		Genre: pgtype.Text{String: genre, Valid: genre != ""},
	})
	if err != nil {
		return fmt.Errorf("save questions: %w", err)
	}
	if !marked {
		return nil
	}

	for i, question := range questions {
		if err := insertQuestion(ctx, q, id, i+1, question); err != nil {
			return fmt.Errorf("save questions: question %d: %w", i+1, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("save questions: %w", err)
	}
	return nil
}

// SaveFailureReason は、articleID の記事に、問いを作れなかった理由と、作ろうとした日時を残す。
// 検証で問いが2問に届かなかったときと、モデルが返事を断ったときに使う。
//
// 記事に「問いを作った日時」がもう入っているときは、何も入れずに nil を返す（SaveQuestions と同じ）。
//
// 次のときはエラーを返し、何も入れない。
//   - reason が空文字か、空白だけ（理由のない行は「問いを作れた記事」と読まれるため）
//   - articleID の記事がない
func SaveFailureReason(ctx context.Context, pool *pgxpool.Pool, articleID string, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("save failure reason: %w", errEmptyFailureReason)
	}

	id, err := parseArticleID(articleID)
	if err != nil {
		return fmt.Errorf("save failure reason: %w", err)
	}

	// 入れるのは記事の1行だけなので、トランザクションは張らない。
	// 日時がもう入っていたとき（marked が false）も、することはない
	_, err = markGenerated(ctx, db.New(pool), db.MarkQuestionsGeneratedParams{
		ID:            id,
		FailureReason: pgtype.Text{String: reason, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("save failure reason: %w", err)
	}
	return nil
}

// parseArticleID は、文字列の記事の ID を、DB に渡す型に直す。
// UUID として読めない ID の記事は DB にないので、errArticleNotFound にする。
func parseArticleID(articleID string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(articleID); err != nil {
		return pgtype.UUID{}, fmt.Errorf("%w: %q", errArticleNotFound, articleID)
	}
	return id, nil
}

// markGenerated は、params.ID の記事に「問いを作った日時」と、あれば理由とジャンルを入れる。
// 入れたら true、日時がもう入っていて何も入れなかったら false を返す。記事がないときは errArticleNotFound。
func markGenerated(ctx context.Context, q *db.Queries, params db.MarkQuestionsGeneratedParams) (bool, error) {
	rows, err := q.MarkQuestionsGenerated(ctx, params)
	if err != nil {
		return false, err
	}
	if rows == 1 {
		return true, nil
	}

	// 0 行なのは、日時がもう入っているか、記事がないか。記事があるかを見て分ける
	exists, err := q.ArticleExists(ctx, params.ID)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, fmt.Errorf("%w: %s", errArticleNotFound, params.ID.String())
	}
	return false, nil
}

// insertQuestion は、問い1つと、その要点、根拠の引用、引用と要点の結び付きを入れる。
// position は記事の中での順番（1始まり）。
func insertQuestion(ctx context.Context, q *db.Queries, articleID pgtype.UUID, position int, question VerifiedQuestion) error {
	questionID, err := q.InsertQuestion(ctx, db.InsertQuestionParams{
		ArticleID: articleID,
		Position:  int32(position),
		Body:      question.Body,
	})
	if err != nil {
		return err
	}

	// 要点を入れ、ID を並びのまま覚えておく。引用の Supports が、この並びの番号（1始まり）で要点を指すため
	keyPointIDs := make([]pgtype.UUID, 0, len(question.KeyPoints))
	for i, body := range question.KeyPoints {
		keyPointID, err := q.InsertKeyPoint(ctx, db.InsertKeyPointParams{
			QuestionID: questionID,
			Position:   int32(i + 1),
			Body:       body,
		})
		if err != nil {
			return err
		}
		keyPointIDs = append(keyPointIDs, keyPointID)
	}

	for _, evidence := range question.Evidence {
		quoteID, err := q.InsertEvidenceQuote(ctx, db.InsertEvidenceQuoteParams{
			QuestionID: questionID,
			Quote:      evidence.Quote,
			Heading:    evidence.Heading,
		})
		if err != nil {
			return err
		}

		for _, n := range evidence.Supports {
			// 検証を通っていれば起きない。通っていない問いが来ても、範囲の外を読んで panic しないように止める
			if n < 1 || n > len(keyPointIDs) {
				return fmt.Errorf("%w: %d (key points: %d)", errSupportsOutOfRange, n, len(keyPointIDs))
			}
			err := q.InsertEvidenceKeyPoint(ctx, db.InsertEvidenceKeyPointParams{
				QuestionID:      questionID,
				EvidenceQuoteID: quoteID,
				KeyPointID:      keyPointIDs[n-1],
			})
			if err != nil {
				return err
			}
		}
	}

	return nil
}
