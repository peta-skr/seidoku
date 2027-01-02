package article

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// テストケースの一覧は Issue #58 の12月29日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。

// listTestArticle は、テストで DB に入れる記事1つ。
type listTestArticle struct {
	id            string
	title         string
	finalURL      string
	sourceURL     string
	registeredAt  time.Time
	generatedAt   *time.Time // 問いを作った日時。まだ作っていなければ nil
	failureReason *string    // 問いを作れなかった理由。作れなかった記事でなければ nil
	genre         *string    // ジャンル。まだ付いていなければ nil
	questions     []string   // 問いの文。position は、この並びの順に付ける
}

// List が、問いがある記事だけを、新しく登録した順に返すことを確かめる。
// 記事の題と問いの文は自作。
func TestServiceList(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC) }
	generatedAt := day(27)
	reason := "根拠のある問いが2問に満たなかった"
	genre := "Go"

	// 登録した順は、古いほうから context、channel、errors。
	// ID の順も、題の順も、問いの数の順も、これと変えてある。ほかのもので並べていたら、テストが落ちるようにするため。
	// source_url は、final_url と違う値にする。取り違えに気づけるようにするため
	contextArticle := listTestArticle{
		id:           "0193b3c4-0000-7000-8000-000000000002",
		title:        "Go の context を理解する",
		finalURL:     "https://example.com/articles/go-context",
		sourceURL:    "https://www.example.com/articles/go-context/",
		registeredAt: day(20),
		generatedAt:  &generatedAt,
		questions: []string{
			"context は、何を関数の間で伝えるための仕組みか。",
			"context を構造体のフィールドに持たせないほうがよいのは、なぜか。",
			"WithCancel が返す cancel を呼ばないと、何が起きるか。",
		},
		// channel と errors には、ジャンルを付けない。付いていない記事では空文字が返ることも見るため
		genre: &genre,
	}
	channelArticle := listTestArticle{
		id:           "0193b3c4-0000-7000-8000-000000000003",
		title:        "チャネルの閉じ方",
		finalURL:     "https://example.com/articles/close-channel",
		sourceURL:    "https://www.example.com/articles/close-channel/",
		registeredAt: day(22),
		generatedAt:  &generatedAt,
		questions: []string{
			"チャネルを閉じるのは、送る側と受ける側のどちらか。",
			"閉じたチャネルから受け取ると、何が返るか。",
		},
	}
	errorsArticle := listTestArticle{
		id:           "0193b3c4-0000-7000-8000-000000000001",
		title:        "エラーを包む",
		finalURL:     "https://example.com/articles/wrap-errors",
		sourceURL:    "https://www.example.com/articles/wrap-errors/",
		registeredAt: day(23),
		generatedAt:  &generatedAt,
		questions: []string{
			"%w と %v で包むと、何が変わるか。",
			"errors.Is は、包まれたエラーをどう探すか。",
			"errors.As を使うのは、どんなときか。",
			"エラーを包まないほうがよいのは、どんなときか。",
		},
	}
	// 問いを作れなかった記事
	failedArticle := listTestArticle{
		id:            "0193b3c4-0000-7000-8000-000000000004",
		title:         "短いメモ",
		finalURL:      "https://example.com/articles/short-note",
		sourceURL:     "https://www.example.com/articles/short-note/",
		registeredAt:  day(24),
		generatedAt:   &generatedAt,
		failureReason: &reason,
	}
	// 問いを作る途中で API につながらず、登録し直しを待っている記事
	waitingArticle := listTestArticle{
		id:           "0193b3c4-0000-7000-8000-000000000005",
		title:        "select の使い方",
		finalURL:     "https://example.com/articles/select",
		sourceURL:    "https://www.example.com/articles/select/",
		registeredAt: day(26),
	}

	contextItem := ListItem{ID: contextArticle.id, Title: contextArticle.title, SourceURL: contextArticle.sourceURL, QuestionCount: 3, Genre: genre}
	channelItem := ListItem{ID: channelArticle.id, Title: channelArticle.title, SourceURL: channelArticle.sourceURL, QuestionCount: 2}
	errorsItem := ListItem{ID: errorsArticle.id, Title: errorsArticle.title, SourceURL: errorsArticle.sourceURL, QuestionCount: 4}

	tests := []struct {
		name     string
		articles []listTestArticle // DB に入れる記事。この並びの順に入れる
		want     []ListItem
	}{
		{
			name: "1 問いがある記事が、新しく登録した順に、題、URL、問いの数、ジャンルつきで返る",
			// 登録した順でも、その逆でもない順に入れる。入れた順に返っていたら、落ちるようにするため
			articles: []listTestArticle{channelArticle, contextArticle, errorsArticle},
			want:     []ListItem{errorsItem, channelItem, contextItem},
		},
		{
			name:     "2 問いを作れなかった記事は出ない",
			articles: []listTestArticle{contextArticle, failedArticle},
			want:     []ListItem{contextItem},
		},
		{
			name:     "3 問いがまだない記事は出ない",
			articles: []listTestArticle{contextArticle, waitingArticle},
			want:     []ListItem{contextItem},
		},
		// want の []ListItem{} は、nil とは等しくない。空のときに nil を返していないことも、ここで分かる
		{
			name:     "4 記事が1つもないと、空の一覧が返る",
			articles: nil,
			want:     []ListItem{},
		},
		{
			name:     "4 問いがない記事しかないと、空の一覧が返る",
			articles: []listTestArticle{failedArticle, waitingArticle},
			want:     []ListItem{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			pool := testdb.New(t)
			for _, a := range tt.articles {
				insertListTestArticle(t, ctx, pool, a)
			}

			// List は取得も生成もしないので、fetcher と maker は渡さない
			got, err := newTestService(pool, nil, nil, nil).List(ctx)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("List = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// insertListTestArticle は、記事 a と、その問いを DB に入れる。
// 登録した日時と ID を決めて入れたいので、register は使わない。
func insertListTestArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, a listTestArticle) {
	t.Helper()

	_, err := pool.Exec(ctx,
		`INSERT INTO articles (id, final_url, source_url, title, content, content_hash, fetched_at, questions_generated_at, questions_failure_reason, genre)
		 VALUES ($1, $2, $3, $4, '本文', 'hash', $5, $6, $7, $8)`,
		a.id, a.finalURL, a.sourceURL, a.title, a.registeredAt, a.generatedAt, a.failureReason, a.genre,
	)
	if err != nil {
		t.Fatalf("insert article %q: %v", a.title, err)
	}

	for i, body := range a.questions {
		_, err := pool.Exec(ctx,
			"INSERT INTO questions (article_id, position, body) VALUES ($1, $2, $3)",
			a.id, i+1, body,
		)
		if err != nil {
			t.Fatalf("insert question %d of article %q: %v", i+1, a.title, err)
		}
	}
}
