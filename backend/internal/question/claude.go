package question

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	_ "embed"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

//go:embed prompt.md
var prompt string

// ClaudeGenerator は Claude の API を呼んで問いを作る。Generator の実装。
// モデルや出力の上限のように、呼ぶたびに変わらない設定を持つ。NewClaudeGenerator で作る。
type ClaudeGenerator struct {
	client      anthropic.Client
	model       string
	outputLimit int64
	effort      anthropic.OutputConfigEffort
	timeLimit   time.Duration
}

const (
	// defaultModel は、問いを作るモデル。費用を抑えて、1人が登録できる回数を増やすために選んだ（ADR 0003）
	defaultModel = "claude-sonnet-5-6"
	// defaultOutputLimit は出力の上限（トークン数）。モデルが考える分（thinking）もこの中に入る。
	// 本物の API で測って決めた。測った中でいちばん多かった回（6312 トークン）の、約2.5倍にあたる。
	// くわしい理由は docs/adr/0003-question-generation-llm.md にある
	defaultOutputLimit = 16000
	// defaultEffort は考える深さ。指定しないとモデルの既定で動くが、既定はモデルごとに違う。
	// 出力の上限は、この深さで測った数字が根拠。モデルを変えたときに深さだけが勝手に変わらないよう、明示で書く
	defaultEffort = anthropic.OutputConfigEffortMedium
	// defaultTimeLimit は、Generate の1回を待つ長さ。SDK の自動のやり直しも、この中に入る。
	// 公開するときに使う Vercel は、Go の返事を120秒までしか待たない。記事の取得（10秒まで）と合わせて、それに収まる長さにする。
	// 本物の API で測った中で、いちばん遅かった回は59秒
	defaultTimeLimit = 100 * time.Second
)

// stopReasonSchemaEnforcementFailed は、返事がスキーマに合わなかったときの stop_reason。
// 今使っている版の SDK には、この値の定数がない
const stopReasonSchemaEnforcementFailed anthropic.StopReason = "schema_enforcement_failed"

// NewClaudeGenerator は既定の設定（モデルは defaultModel）の ClaudeGenerator を作る。
// client は呼ぶ側が作って渡す。テストでは、偽の API サーバーに向けた client を渡す。
func NewClaudeGenerator(client anthropic.Client) *ClaudeGenerator {
	return &ClaudeGenerator{
		client:      client,
		model:       defaultModel,
		outputLimit: defaultOutputLimit,
		effort:      defaultEffort,
		timeLimit:   defaultTimeLimit,
	}
}

// Generate は Generator の Generate を満たす。
// API を1回呼び、返事のテキスト（構造化出力の JSON）を LLMResult に読む。
// 失敗は、やり直せば通るかどうかを呼ぶ側が決められるように、種類を付けた *GenerateError で返す。
func (g *ClaudeGenerator) Generate(ctx context.Context, title, content string) (LLMResult, error) {
	// 期限は、1回の試行ではなく、やり直しを含めた全体にかける。
	// 時間切れになるのは、API の側の障害か、記事が大きすぎるときで、すぐにやり直しても通らないため
	ctx, cancel := context.WithTimeout(ctx, g.timeLimit)
	defer cancel()

	userMessage := generateUserMessage(title, content)

	// API呼び出し
	res, err := g.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     g.model,
		MaxTokens: g.outputLimit,
		System: []anthropic.TextBlockParam{
			{Text: prompt},
		},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(userMessage)),
		},
		OutputConfig: anthropic.OutputConfigParam{
			Format: anthropic.JSONOutputFormatParam{
				Schema: outputSchema(),
			},
			Effort: g.effort,
		},
	})
	if err != nil {
		// ctx が取り消された
		if errors.Is(err, context.Canceled) {
			return LLMResult{}, err
		}

		var apiErr *anthropic.Error
		var netErr net.Error
		// 取り消しでもAPIのエラーでもない場合
		if !errors.As(err, &apiErr) {
			if errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) {
				return LLMResult{}, &GenerateError{Kind: GenerateUnavailable, Err: err}
			}
			// API キーもサインインもないときは、SDK が要求を送る前にエラーを返す。
			// 通信していないので net.Error にならない。待っても直らないので、つながらない失敗と分ける
			return LLMResult{}, &GenerateError{Kind: GenerateRequestRejected, Err: err}
		}

		switch {
		case apiErr.StatusCode == http.StatusTooManyRequests, apiErr.StatusCode >= http.StatusInternalServerError:
			return LLMResult{}, &GenerateError{Kind: GenerateUnavailable, Err: err}
		default:
			return LLMResult{}, &GenerateError{Kind: GenerateRequestRejected, Err: err}
		}
	}

	switch res.StopReason {
	case anthropic.StopReasonEndTurn:
		// 最後まで書き終えた返事。何もせず、下の text を探す処理へ進む
	case anthropic.StopReasonMaxTokens:
		return LLMResult{}, &GenerateError{Kind: GenerateTruncated}
	case anthropic.StopReasonRefusal:
		return LLMResult{}, &GenerateError{Kind: GenerateRefused}
	case stopReasonSchemaEnforcementFailed:
		// 返事がスキーマに合わなかった。中身は空か、途中で切れていることがあるので、読まずに捨てる。
		// 要求は正しく、もう一度送れば通ることがあるので、つながらないときと同じ種類にする。
		// 続けて起きたときにログで探せるように、終わり方を原因として入れる
		return LLMResult{}, &GenerateError{
			Kind: GenerateUnavailable,
			Err:  fmt.Errorf("stop_reason %q", res.StopReason),
		}
	default:
		// どの終わり方だったかをログで読めるように、原因として入れる
		return LLMResult{}, &GenerateError{
			Kind: GenerateInvalidOutput,
			Err:  fmt.Errorf("unexpected stop_reason %q", res.StopReason),
		}
	}

	// JSON は、最後の text のブロックから読む。前のブロックには、書きかけの JSON が入ることがあるため
	var text string

	for _, block := range res.Content {
		if block.Type == "text" {
			text = block.Text
		}
	}

	// text のブロックがない場合と、最後のブロックの中身が空の場合を、まとめて見る。
	// どちらも読める中身がないので、同じ失敗にする
	if text == "" {
		return LLMResult{}, &GenerateError{
			Kind: GenerateInvalidOutput,
			Err:  errors.New("no text in response"),
		}
	}

	var llm LLMResult
	if err := json.Unmarshal([]byte(text), &llm); err != nil {
		return LLMResult{}, &GenerateError{Kind: GenerateInvalidOutput, Err: err}
	}

	return llm, nil
}

func generateUserMessage(title, content string) string {
	return fmt.Sprintf("<article>\n<title>%s</title>\n<content>\n%s\n</content>\n</article>", title, content)
}

// schemaJSON は、構造化出力に渡す JSON Schema。LLMResult の形と合わせてある。
//
//go:embed schema.json
var schemaJSON []byte

// schemaParts は、schemaJSON をいちばん外側のキー（type、properties など）で分けたもの。
// プログラムの開始時に1回だけ作る。
var schemaParts = mustSplitSchema(schemaJSON)

// mustSplitSchema は data のいちばん外側だけを読み、キーごとの中身を JSON の文字のまま返す。
// 読めないときは panic する。schema.json はビルドのときに取り込むので、読めないのはコードの誤りで、
// 要求を送るときではなく開始時に気づけるようにする（regexp.MustCompile と同じ考え方）。
func mustSplitSchema(data []byte) map[string]json.RawMessage {
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(data, &parts); err != nil {
		panic(fmt.Sprintf("question: schema.json を読めない: %v", err))
	}
	return parts
}

// outputSchema は、要求の output_config.format に渡す JSON Schema を返す。呼ぶたびに新しいマップを作る。
//
// 中身を map[string]any に読み直さず、json.RawMessage（JSON の文字のまま）で持つのは、項目の順を保つため。
// 構造化出力は、スキーマの properties に書いた順で項目を出力する。Go の map は JSON にするとキーが名前順に並ぶので、
// map に読み直すと、要点の番号を指す evidence が、key_points より先に出力されてしまう。
func outputSchema() map[string]any {
	schema := make(map[string]any, len(schemaParts))
	for key, part := range schemaParts {
		schema[key] = part
	}
	return schema
}

// *ClaudeGenerator が Generator を満たすことを、ビルドのときに確かめる。
var _ Generator = (*ClaudeGenerator)(nil)
