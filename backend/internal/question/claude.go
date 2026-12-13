package question

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// ClaudeGenerator は Claude の API を呼んで問いを作る。Generator の実装。
// モデルや出力の上限のように、呼ぶたびに変わらない設定を持つ。NewClaudeGenerator で作る。
type ClaudeGenerator struct {
	client      anthropic.Client
	model       string
	outputLimit int64
}

const (
	defaultModel = "claude-opus-5-5"
	// defaultOutputLimit は出力の上限（トークン数）。モデルが考える分（thinking）もこの中に入る。
	// 仮の値で、動かして測ってから決める
	defaultOutputLimit = 16000
)

// NewClaudeGenerator は既定の設定（モデルは defaultModel）の ClaudeGenerator を作る。
// client は呼ぶ側が作って渡す。テストでは、偽の API サーバーに向けた client を渡す。
func NewClaudeGenerator(client anthropic.Client) *ClaudeGenerator {
	return &ClaudeGenerator{
		client:      client,
		model:       defaultModel,
		outputLimit: defaultOutputLimit,
	}
}

// Generate は Generator の Generate を満たす。
// API を1回呼び、返事のテキスト（構造化出力の JSON）を LLMResult に読む。
// 失敗は、やり直せば通るかどうかを呼ぶ側が決められるように、種類を付けた *GenerateError で返す。
func (g *ClaudeGenerator) Generate(ctx context.Context, title, content string) (LLMResult, error) {
	// TODO: 要求の組み立ては仮。プロンプト、本文をタグで区切る渡し方、JSON Schema はまだ入れていない

	// API呼び出し
	res, err := g.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     g.model,
		MaxTokens: g.outputLimit,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(title + content)),
		},
	})
	if err != nil {
		// ctx が取り消された
		if errors.Is(err, context.Canceled) {
			return LLMResult{}, err
		}

		var apiErr *anthropic.Error
		// 取り消しでもAPIのエラーでもない場合
		if !errors.As(err, &apiErr) {
			return LLMResult{}, &GenerateError{Kind: GenerateUnavailable, Err: err}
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
	default:
		// どの終わり方だったかをログで読めるように、原因として入れる
		return LLMResult{}, &GenerateError{
			Kind: GenerateInvalidOutput,
			Err:  fmt.Errorf("unexpected stop_reason %q", res.StopReason),
		}
	}

	// text のブロックを探す
	var text string

	for _, block := range res.Content {
		if block.Type == "text" {
			text = block.Text
			break
		}
	}

	// text のブロックがない場合と、ブロックはあるが中身が空の場合を、まとめて見る。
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

// *ClaudeGenerator が Generator を満たすことを、ビルドのときに確かめる。
var _ Generator = (*ClaudeGenerator)(nil)
