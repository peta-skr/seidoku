package question

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// makeTestUserID は、Make に渡す利用者の ID。数えるのは偽物なので、DB にはいなくてよい。
const makeTestUserID = "0193b3c4-8000-7000-8000-0000000000aa"

// fakeLimiter は、callLimiter の偽物。Take が呼ばれた回数と、渡された利用者を覚える。
type fakeLimiter struct {
	err    error // Take が返すエラー
	calls  int
	userID string
}

func (l *fakeLimiter) Take(ctx context.Context, userID string) error {
	l.calls++
	l.userID = userID
	return l.err
}

// LLM を呼んだ回数を、いつ数えるかを確かめる。
// テストケースの一覧は Issue #66 の1月2日のコメント（PR 4）にある。サブテストの名前の先頭の番号は、その一覧の番号。
func TestMakeCountsCalls(t *testing.T) {
	errLimit := errors.New("上限に達した")

	tests := []struct {
		name          string
		content       string
		limiterErr    error
		generateErr   error
		wantErr       error
		wantTaken     int // Take を呼ぶ回数
		wantGenerated int // LLM を呼ぶ回数
	}{
		{
			name: "2 LLM につながらなかった回も、1回に数える", content: verifyTestContent,
			generateErr: &GenerateError{Kind: GenerateUnavailable}, wantErr: &GenerateError{Kind: GenerateUnavailable},
			wantTaken: 1, wantGenerated: 1,
		},
		{
			name: "2 LLM が断った回も、1回に数える", content: verifyTestContent,
			generateErr: &GenerateError{Kind: GenerateRefused},
			wantTaken:   1, wantGenerated: 1,
		},
		{
			name: "4 本文が長すぎるときは、数えない", content: strings.Repeat("あ", maxContentChars+1),
			wantTaken: 0, wantGenerated: 0,
		},
		{
			name: "1 と 18 数える係がエラーを返したら、LLM を呼ばない", content: verifyTestContent,
			limiterErr: errLimit, wantErr: errLimit,
			wantTaken: 1, wantGenerated: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			pool := testdb.New(t)
			articleID := insertTestArticle(t, ctx, pool, "a")
			g := fakeGenerator{err: tt.generateErr}
			l := fakeLimiter{err: tt.limiterErr}

			err := NewMaker(&g, pool, &l).Make(ctx, makeTestUserID, articleID, "Go の context", tt.content)

			if (err == nil) != (tt.wantErr == nil) || (err != nil && err.Error() != tt.wantErr.Error()) {
				t.Errorf("Make = %v, want %v", err, tt.wantErr)
			}
			if l.calls != tt.wantTaken {
				t.Errorf("Take を呼んだ回数 = %d, want %d", l.calls, tt.wantTaken)
			}
			if l.calls > 0 && l.userID != makeTestUserID {
				t.Errorf("Take に渡った利用者 = %q, want %q", l.userID, makeTestUserID)
			}
			if g.calls != tt.wantGenerated {
				t.Errorf("LLM を呼んだ回数 = %d, want %d", g.calls, tt.wantGenerated)
			}

			// エラーで終わった記事には、何も残らない。次に登録したときに、やり直せる
			if result := selectArticleResult(t, ctx, pool, articleID); result.generatedAt.Valid != (tt.wantErr == nil) {
				t.Errorf("questions_generated_at がある = %t, want %t", result.generatedAt.Valid, tt.wantErr == nil)
			}
		})
	}
}
