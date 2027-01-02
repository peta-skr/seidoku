package question

import (
	"context"
	"errors"
	"log/slog"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// maxContentChars は、問いを作る本文の字数の上限。バイト数ではなく、文字の数。
	// 11.6万字の文書が、1回の呼び出しで通ることを測って決めた（ADR 0003）
	maxContentChars = 100_000

	// refusedFailureReason は、モデルが返事を断ったときに、記事に残す文
	refusedFailureReason = "AI がこの記事の問いを作ることを断りました。"
	// tooLongFailureReason は、本文が maxContentChars を超えたときに、記事に残す文
	tooLongFailureReason = "記事が長すぎるため、問いを作れませんでした。"
)

// callLimiter は、LLM を呼ぶ回数の上限を守る係。実物は quota.Limiter で、main.go が渡す。
type callLimiter interface {
	// Take は、userID の利用者が LLM を1回呼ぶことを残す。上限に達していたら、エラーを返す
	Take(ctx context.Context, userID string) error
}

// Maker は、記事の本文から問いを作って保存する流れ（生成、検証、保存）をまとめる。
// 起動してから変わらないもの（生成の部品、DB の接続、回数の上限を守る係）を持つ。
type Maker struct {
	generator Generator
	pool      *pgxpool.Pool
	limiter   callLimiter
}

// NewMaker は、g で問いの候補を作り、p の DB に保存する Maker を返す。g を呼ぶ回数は、l で数える。
func NewMaker(g Generator, p *pgxpool.Pool, l callLimiter) *Maker {
	return &Maker{
		generator: g,
		pool:      p,
		limiter:   l,
	}
}

// Make は、articleID の記事の問いを、title と content から作って保存する。
// LLM を呼んだ回数は、userID の利用者の分として数える。本文が長すぎて LLM を呼ばなかったときは、数えない。
//
// 記事に結果が残ったら、nil を返す。結果は、次のどちらか。
//   - 問いを作れた：検証を通った問いと、記事のジャンルを保存する。LLM が一覧にないジャンルを返したときは、問いだけを保存する
//   - 問いを作れなかった：理由を記事に残す。本文が maxContentChars を超えた、モデルが返事を断った、
//     検証を通った問いが minQuestions に届かなかった、の3つ
//
// 記事にもう結果があるときも、nil を返す。前の結果は書き換えない。
// どちらの結果になったかは返さないので、呼ぶ側は、記事を DB から読み直して知る。
//
// 次のときはエラーを返し、記事には何も残さない。次に呼ばれたときに、またやり直せる。
//   - 回数の上限に達していたか、回数を残せなかった：LLM は呼ばない。上限を守る係のエラーを、そのまま返す
//   - 生成に失敗した（モデルが断ったときを除く）：errors.As で *GenerateError を取り出し、Kind で種類を見る
//   - 保存に失敗した（articleID の記事がないときを含む）
func (m *Maker) Make(ctx context.Context, userID, articleID, title, content string) error {
	// 長すぎる本文は、生成を呼ばずに、理由を残して終わる
	contentCount := utf8.RuneCountInString(content)
	if contentCount > maxContentChars {
		return SaveFailureReason(ctx, m.pool, articleID, tooLongFailureReason)
	}

	// 呼ぶ前に数える。あとで数えると、問いができる前に次々と登録されたときに、上限を超えて呼んでしまう
	if err := m.limiter.Take(ctx, userID); err != nil {
		return err
	}

	// 問いの候補を作成
	result, err := m.generator.Generate(ctx, title, content)
	if err != nil {
		var ge *GenerateError
		if errors.As(err, &ge) && ge.Kind == GenerateRefused {
			return SaveFailureReason(ctx, m.pool, articleID, refusedFailureReason)
		}
		return err
	}

	// 自己申告は保存しない。プロンプトを直すときの材料として、ログにだけ残す
	slog.InfoContext(ctx, "自己申告", "article_id", articleID, "unit_fit", result.SelfReport.UnitFit, "difficulties", result.SelfReport.Difficulties)

	verifyResult := Verify(result, content)

	// 捨てた問いは、問いを作れなかったときにも残したいので、結果で分かれる前に出す。
	// no は、LLM が返した並びの何番目か（1始まり）
	for _, d := range verifyResult.Discarded {
		slog.InfoContext(ctx, "捨てた問い", "article_id", articleID, "no", d.Index+1, "body", d.Body, "reason", d.Reason.String())
	}

	if verifyResult.FailureReason != "" {
		return SaveFailureReason(ctx, m.pool, articleID, verifyResult.FailureReason)
	}

	// ジャンルは、カードの絵を選ぶためのもの。一覧になくても問いは使えるので、ジャンルだけを空にして、問いは保存する
	genre, ok := findGenre(result.Genre)
	if !ok {
		slog.WarnContext(ctx, "一覧にないジャンル", "article_id", articleID, "genre", result.Genre)
	}

	return SaveQuestions(ctx, m.pool, articleID, verifyResult.Questions, genre)
}
