package question

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #68 の12月30日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。
// 一覧の API がジャンルを返すこと（5）は、internal/article と internal/httpapi の、一覧のテストで確かめる。

// TestMakeGenre は、LLM が返したジャンルが、記事にどう残るかを確かめる。
func TestMakeGenre(t *testing.T) {
	// 検証を通る問い。2問以上あるので、問いは保存される
	enough := []Question{verifyQuestionA, verifyQuestionB, verifyQuestionC}

	tests := []struct {
		name      string
		llmGenre  string     // LLM が返したジャンル
		questions []Question // LLM が返した問い
		want      string     // 記事に残るジャンル。空文字なら NULL
		wantCount int        // 記事に残る問いの数
	}{
		{"1 一覧にあるジャンルは、そのまま保存される", "PostgreSQL", enough, "PostgreSQL", 3},
		{"1 大きい分類も、そのまま保存される", "データベース", enough, "データベース", 3},
		{"2 大文字と小文字だけが違う値は、一覧の表記で保存される", "google cloud", enough, "Google Cloud", 3},
		{"3 一覧にない値なら、問いは保存され、ジャンルは空になる", "Golang", enough, "", 3},
		{"3 空文字でも、問いは保存され、ジャンルは空になる", "", enough, "", 3},
		{"4 問いを作れなかった記事には、ジャンルが入らない", "Go", enough[:1], "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			pool := testdb.New(t)
			articleID := insertTestArticle(t, ctx, pool, "a")
			// 問いを作らない記事も入れておく。記事を絞らずに書き換えていたら、落ちるようにするため
			otherID := insertTestArticle(t, ctx, pool, "b")

			g := fakeGenerator{llmResult: LLMResult{Questions: tt.questions, Genre: tt.llmGenre}}

			if err := NewMaker(&g, pool, &fakeLimiter{}).Make(ctx, makeTestUserID, articleID, "Go の context", verifyTestContent); err != nil {
				t.Fatalf("Make: %v", err)
			}

			got := selectGenre(t, ctx, pool, articleID)
			if want := (pgtype.Text{String: tt.want, Valid: tt.want != ""}); got != want {
				t.Errorf("genre = %+v, want %+v", got, want)
			}
			if got := countQuestions(t, ctx, pool, articleID); got != tt.wantCount {
				t.Errorf("questions = %d, want %d", got, tt.wantCount)
			}
			if got := selectGenre(t, ctx, pool, otherID); got.Valid {
				t.Errorf("genre of the other article = %q, want NULL", got.String)
			}
		})
	}
}

// TestPromptGenresMatchSchema は、prompt.md のジャンルの一覧と、schema.json の enum が、並びまで同じことを確かめる（6）。
//
// 片方にだけ足しても、ほかのテストは落ちない。プロンプトにだけ足すと、LLM はそのジャンルを選べない。
// スキーマにだけ足すと、LLM は選び方を知らないまま選ぶことになる。
func TestPromptGenresMatchSchema(t *testing.T) {
	// 手元の Git の設定によっては、改行が CRLF になっている
	text := strings.ReplaceAll(prompt, "\r\n", "\n")

	_, rest, found := strings.Cut(text, "16. ジャンルの一覧\n")
	if !found {
		t.Fatal("prompt.md に「16. ジャンルの一覧」の行がない")
	}
	list, _, _ := strings.Cut(rest, "\n\n")

	// 1行は「    - 大きい分類：ジャンル、ジャンル」の形。中のジャンルがない分類は、分類の名前だけになる
	separator := regexp.MustCompile("[：、]")
	var inPrompt []string
	for _, line := range strings.Split(list, "\n") {
		inPrompt = append(inPrompt, separator.Split(strings.TrimPrefix(line, "    - "), -1)...)
	}

	if !slices.Equal(inPrompt, genres) {
		t.Errorf("ジャンルの一覧が違う\nprompt.md にだけある: %q\nschema.json にだけある: %q\n（どちらも空なら、並びか個数が違う）",
			missingFrom(inPrompt, genres), missingFrom(genres, inPrompt))
	}
}

// selectGenre は、DB にある記事のジャンルを読む。
func selectGenre(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string) pgtype.Text {
	t.Helper()

	var genre pgtype.Text
	if err := pool.QueryRow(ctx, "SELECT genre FROM articles WHERE id = $1", articleID).Scan(&genre); err != nil {
		t.Fatalf("select genre of article %s: %v", articleID, err)
	}
	return genre
}
