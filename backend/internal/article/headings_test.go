package article

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// headingsTestText は、見出しの間に入れる段落。文章はこのテストのために書いたもの。
// go-readability は、取り出した本文が500字に満たないと、飾りを消さずに取り出し直す。
// そうなると、直す前のコードでも見出しが残ってしまうので、1つの段落を長めにしてある。
const headingsTestText = `<p>索引を逆の順に読むと、前の順に読むときより遅くなることがあります。ページの中の行は、前から後ろへたどれるように並んでいるので、後ろへ戻るときには、そのたびに手前の行を探し直すことになるからです。件数が少ないうちは気づきませんが、行が増えるほど差が開きます。</p>
<p>そこで、同じ問い合わせを、並べる向きだけを変えて何度か実行し、かかった時間を比べました。一度目は、ページを読み込む時間が入るので、記録から外しています。二度目からの時間の平均を、表にまとめました。手元の環境で測った値なので、環境が違えば結果も変わります。</p>`

// headingsTests の番号は、Issue #80 のテストケースの一覧に合わせてある。
var headingsTests = []struct {
	name string
	// title はページの題。<title> に入れる
	title string
	// body は <body> の中身。TEXT と書いた所に、headingsTestText を入れる
	body string
	// want は、取り出した本文にある見出しの行の全部
	want []string
}{
	// 残るもの
	{
		name:  "1. 題と同じ英単語が入ったh2は残る",
		title: "MySQL の逆順のスキャンはなぜ遅いのか",
		body: `<header class="page-header"><h1>MySQL の逆順のスキャンはなぜ遅いのか</h1></header>
<article>TEXT
<h2 id="mysql-report">MySQL への報告と修正の状況</h2>TEXT
<h2 id="summary">まとめ</h2>TEXT</article>`,
		want: []string{"## MySQL への報告と修正の状況", "## まとめ"},
	},
	{
		name:  "2. idにheaderが入ったh2は残る",
		title: "CORS のエラー文の読み方",
		body: `<header class="page-header"><h1>CORS のエラー文の読み方</h1></header>
<article>TEXT
<h2 id="is-not-allowed-by-access-control-allow-headers">is not allowed by Access-Control-Allow-Headers</h2>TEXT
<h2 id="summary">まとめ</h2>TEXT</article>`,
		want: []string{"## is not allowed by Access-Control-Allow-Headers", "## まとめ"},
	},
	{
		name:  "3. 題と同じ英単語が入ったh2と、idにheaderが入ったh2が、2つずつあっても全部残る",
		title: "CORS のエラー文の読み方",
		body: `<header class="page-header"><h1>CORS のエラー文の読み方</h1></header>
<article>TEXT
<h2 id="cors-1">CORS とは</h2>TEXT
<h2 id="access-control-allow-headers">許すヘッダーの一覧</h2>TEXT
<h2 id="cors-2">CORS を設定する</h2>TEXT
<h2 id="access-control-expose-headers">見せるヘッダーの一覧</h2>TEXT</article>`,
		want: []string{"## CORS とは", "## 許すヘッダーの一覧", "## CORS を設定する", "## 見せるヘッダーの一覧"},
	},
	{
		name:  "4. h2からh6までが、元の段のまま残る",
		title: "索引を逆の順に読む",
		body: `<header class="page-header"><h1>索引を逆の順に読む</h1></header>
<article>TEXT
<h2>二段目</h2>TEXT
<h3>三段目</h3>TEXT
<h4>四段目</h4>TEXT
<h5>五段目</h5>TEXT
<h6>六段目</h6>TEXT</article>`,
		want: []string{"## 二段目", "### 三段目", "#### 四段目", "##### 五段目", "###### 六段目"},
	},

	// 今までどおり消えるもの
	{
		name:  "5. 記事の題のh1は、本文に入らない",
		title: "MySQL の逆順のスキャンはなぜ遅いのか",
		body: `<article><h1>MySQL の逆順のスキャンはなぜ遅いのか</h1>TEXT
<h2>まとめ</h2>TEXT</article>`,
		want: []string{"## まとめ"},
	},
	{
		name:  "6. ページの飾りの中の見出しは、本文に入らない",
		title: "索引を逆の順に読む",
		body: `<header class="page-header"><h1>索引を逆の順に読む</h1></header>
<article>TEXT
<h2>まとめ</h2>TEXT
<div class="sidebar"><h2>人気の記事</h2><p>今週よく読まれた記事を、読まれた回数の多い順に並べています。</p></div></article>`,
		want: []string{"## まとめ"},
	},
}

// 見出しは、go-readability に渡す前に整えて、受け取ったあとに戻す。
// 渡し方と戻し方の両方を確かめたいので、Fetch を通して、取り出した本文の見出しを見る。
func TestFetchHeadings(t *testing.T) {
	for _, tt := range headingsTests {
		t.Run(tt.name, func(t *testing.T) {
			page := `<!DOCTYPE html><html lang="ja"><head><meta charset="utf-8"><title>` + tt.title + `</title></head><body>` +
				strings.ReplaceAll(tt.body, "TEXT", headingsTestText) + `</body></html>`

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.Write([]byte(page))
			}))
			t.Cleanup(srv.Close)

			got, err := newTestFetcher().Fetch(t.Context(), srv.URL, nil)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}

			var headings []string
			for line := range strings.Lines(got.Content) {
				if strings.HasPrefix(line, "#") {
					headings = append(headings, strings.TrimSpace(line))
				}
			}
			if !slices.Equal(headings, tt.want) {
				t.Errorf("見出し = %q, want %q", headings, tt.want)
			}
		})
	}
}
