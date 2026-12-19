package question

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// readerTestQuestion は、テストで DB に入れる問い1つ。
type readerTestQuestion struct {
	position int
	body     string
}

// ListByArticle が、記事の問いを、順番の番号の順に返すことを確かめる。
// 問いの文は自作。
func TestReaderListByArticle(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)

	// どのケースでも、記事を2つ入れておく。記事が1つしかないと、
	// WHERE が抜けていてもテストが通ってしまうため。
	articleA := insertReaderTestArticle(t, ctx, pool, "a")
	articleB := insertReaderTestArticle(t, ctx, pool, "b")
	// まだ問いを作っていない記事
	articleEmpty := insertReaderTestArticle(t, ctx, pool, "empty")

	// A の問いは、番号の順に入れる
	questionsA := []readerTestQuestion{
		{position: 1, body: "context は、何を関数の間で伝えるための仕組みか。"},
		{position: 2, body: "context を構造体のフィールドに持たせないほうがよいのは、なぜか。"},
		{position: 3, body: "WithCancel が返す cancel を呼ばないと、何が起きるか。"},
	}
	wantA := insertReaderTestQuestions(t, ctx, pool, articleA, questionsA)

	// B の問いは、番号と逆の順に入れる。番号も、続いていない値にする。
	// 入れた順や ID の順ではなく、番号の順に返ることを見るため
	questionsB := []readerTestQuestion{
		{position: 7, body: "チャネルを閉じるのは、送る側と受ける側のどちらか。"},
		{position: 4, body: "バッファのないチャネルに送ると、いつまで待つか。"},
		{position: 2, body: "select に default があると、何が変わるか。"},
	}
	insertedB := insertReaderTestQuestions(t, ctx, pool, articleB, questionsB)
	// 期待する並びは、入れた順の逆
	wantB := []ArticleQuestion{insertedB[2], insertedB[1], insertedB[0]}

	reader := NewReader(pool)

	t.Run("問いが3つある記事は、番号の順に返る", func(t *testing.T) {
		got, err := reader.ListByArticle(ctx, articleA)
		if err != nil {
			t.Fatalf("ListByArticle(A): %v", err)
		}
		// もう片方の記事（B）の問いが混ざっていないことも、ここで分かる
		if !reflect.DeepEqual(got, wantA) {
			t.Errorf("ListByArticle(A) = %+v, want %+v", got, wantA)
		}
	})

	t.Run("番号と逆の順に入れた問いも、番号の順に返る", func(t *testing.T) {
		got, err := reader.ListByArticle(ctx, articleB)
		if err != nil {
			t.Fatalf("ListByArticle(B): %v", err)
		}
		if !reflect.DeepEqual(got, wantB) {
			t.Errorf("ListByArticle(B) = %+v, want %+v", got, wantB)
		}
	})

	// 問いがないときは、エラーにせず、空の配列を返す。nil ではない（JSON で [] にするため）
	emptyTests := []struct {
		name      string
		articleID string
	}{
		{name: "問いがない記事は、空の配列を返す", articleID: articleEmpty},
		{name: "DB にない記事の ID は、空の配列を返す", articleID: "0193b3c4-ffff-7fff-bfff-ffffffffffff"},
		{name: "UUID として読めない ID は、空の配列を返す", articleID: "not-a-uuid"},
	}
	for _, tt := range emptyTests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := reader.ListByArticle(ctx, tt.articleID)
			if err != nil {
				t.Fatalf("ListByArticle(%q): %v", tt.articleID, err)
			}
			if got == nil {
				t.Errorf("ListByArticle(%q) = nil, want 空の配列", tt.articleID)
			}
			if len(got) != 0 {
				t.Errorf("ListByArticle(%q) = %+v, want 空の配列", tt.articleID, got)
			}
		})
	}
}

// insertReaderTestArticle は、記事の行を1つ入れて、ID を返す。name は、記事ごとに違う値を渡す。
func insertReaderTestArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) string {
	t.Helper()

	url := "https://example.com/reader-test/" + name

	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO articles (final_url, source_url, title, content, content_hash)
		 VALUES ($1, $1, $2, '本文', 'hash') RETURNING id::text`,
		url, "記事 "+name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert article %s: %v", name, err)
	}
	return id
}

// insertReaderTestQuestions は、articleID の記事に、questions を渡された順に入れる。
// 入れた問いを、ID を付けて、渡された順のまま返す。
func insertReaderTestQuestions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, articleID string, questions []readerTestQuestion) []ArticleQuestion {
	t.Helper()

	inserted := make([]ArticleQuestion, 0, len(questions))
	for _, q := range questions {
		var id string
		err := pool.QueryRow(ctx,
			"INSERT INTO questions (article_id, position, body) VALUES ($1, $2, $3) RETURNING id::text",
			articleID, q.position, q.body,
		).Scan(&id)
		if err != nil {
			t.Fatalf("insert question (position %d): %v", q.position, err)
		}
		inserted = append(inserted, ArticleQuestion{ID: id, Body: q.body})
	}
	return inserted
}
