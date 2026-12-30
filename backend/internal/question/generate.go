// Package question は、記事の本文から問いを作る。
// LLM を呼んで問いの候補を受け取るところまでを持つ。
package question

import (
	"context"
	"fmt"
)

// LLMResult は LLM が返した、問いの候補。
// 根拠の検証を通す前のものなので、そのまま保存しない。
type LLMResult struct {
	Questions []Question `json:"questions"`
	// NotGeneratedReason は、問いを作れなかった（または少ししか作れなかった）ときに
	// LLM が返す、記事全体についての理由
	NotGeneratedReason string `json:"not_generated_reason"`
	// Genre は、LLM が一覧から選んだ、記事のジャンル。大文字と小文字が一覧と違うことがあるので、findGenre を通して使う
	Genre string `json:"genre"`
	// SelfReport は LLM の自己申告。保存せず、ログに出す
	SelfReport SelfReport `json:"self_report"`
}

// Question は問い1つ。
type Question struct {
	// Body は問いの文
	Body string `json:"body"`
	// KeyPoints は、答えに入っていてほしい要点
	KeyPoints []string   `json:"key_points"`
	Evidence  []Evidence `json:"evidence"`
}

// Evidence は問いの根拠1つ。本文から抜き出した箇所と、それが支える要点を持つ。
type Evidence struct {
	// Quote は本文から抜き出した箇所。本文にそのままあるかは、根拠の検証で確かめる
	Quote string `json:"quote"`
	// Heading は、その箇所がある見出し
	Heading string `json:"heading"`
	// Supports は、この箇所で説明できる要点の番号。KeyPoints の並びで、1始まり
	Supports []int `json:"supports"`
}

// SelfReport は、生成についての LLM の自己申告。
type SelfReport struct {
	// UnitFit は、記事が問いを作る範囲として適切だったか
	UnitFit string `json:"unit_fit"`
	// Difficulties は、生成で迷った点や、方針を守りにくかった点
	Difficulties string `json:"difficulties"`
}

// Generator は記事の題と本文から、問いの候補を作る。
// 登録の流れは、この interface を通して LLM を呼ぶ。テストでは偽物に差し替える。
type Generator interface {
	// Generate は title と content から問いの候補を作る。
	// 失敗は *GenerateError で返す。ctx が取り消されたときは、ctx のエラーをそのまま返す。
	Generate(ctx context.Context, title, content string) (LLMResult, error)
}

// GenerateErrorKind は生成に失敗した理由の種類。
// 呼ぶ側が、記事に理由を残すかどうかと、ログの出し方をこの種類で決める。
type GenerateErrorKind int

const (
	GenerateUnavailable     GenerateErrorKind = iota + 1 // API につながらない、時間切れ、混雑、API 側のエラー、返事がスキーマに合わなかった
	GenerateRequestRejected                              // API が要求を受け付けなかった（API キーの誤り、クレジット切れ、要求の形の誤りなど）
	GenerateInvalidOutput                                // 返事を使えない（JSON として読めない、テキストがない、想定していない理由で終わった）
	GenerateTruncated                                    // 出力が上限で切れた
	GenerateRefused                                      // モデルが返事を断った
)

// GenerateError は Generate が返す失敗。
// errors.As で取り出して Kind を見る。
type GenerateError struct {
	Kind GenerateErrorKind
	Err  error // もとになったエラー。なければ nil
}

// Error は、失敗の種類と、あればもとになったエラーを1行にして返す。ログに出す文になる。
func (e *GenerateError) Error() string {
	msg := fmt.Sprintf("generate: %s", e.Kind)

	if e.Err != nil {
		msg += fmt.Sprintf(": %v", e.Err)
	}
	return msg
}

// Unwrap は、もとになったエラーを返す。errors.Is と errors.As が、これを通して中のエラーまで見る。
func (e *GenerateError) Unwrap() error {
	return e.Err
}

// String は、種類の名前を返す。ログで種類を見分けるための文で、利用者には見せない。
func (k GenerateErrorKind) String() string {
	switch k {
	case GenerateUnavailable:
		return "unavailable"
	case GenerateRequestRejected:
		return "request rejected"
	case GenerateInvalidOutput:
		return "invalid output"
	case GenerateTruncated:
		return "truncated"
	case GenerateRefused:
		return "refused"
	default:
		return "unknown"
	}
}
