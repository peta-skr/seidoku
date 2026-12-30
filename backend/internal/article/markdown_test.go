package article

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// toMarkdown のテストケース。
// input は html.Parse に渡す HTML、want は toMarkdown が返す文字列全体。
// 本番では go-readability が取り出した本文の木を渡すが、ここでは変換だけを確かめるため readability を通さない。
// html.Parse は足りない <html><head><body> を補うので、toMarkdown にはドキュメント全体の木が渡る。
var toMarkdownTests = []struct {
	name  string
	input string
	want  string
}{
	// 残すもの
	{
		name:  "見出しに#を付ける",
		input: `<h2>見出し</h2><p>本文</p>`,
		want:  "## 見出し\n\n本文",
	},
	{
		name:  "見出しのレベルを#の数で表す（h3〜h5）",
		input: `<h3>三</h3><h4>四</h4><h5>五</h5>`,
		want:  "### 三\n\n#### 四\n\n##### 五",
	},
	{
		name:  "コードブロックを```で囲む",
		input: `<pre><code>fmt.Println("hi")</code></pre>`,
		want:  "```\nfmt.Println(\"hi\")\n```",
	},
	{
		name: "コードブロックの中身はspanで分かれていても、インデントや記号ごとそのまま残す",
		input: "<pre><code><span class=\"k\">func</span> <span class=\"n\">main</span>() {\n" +
			"    x := a_b * 2 // &lt;ok&gt;\n" +
			"}</code></pre>",
		want: "```\nfunc main() {\n    x := a_b * 2 // <ok>\n}\n```",
	},
	{
		name:  "箇条書きを-で表す",
		input: `<ul><li>一つ目</li><li>二つ目</li></ul>`,
		want:  "- 一つ目\n- 二つ目",
	},
	{
		name:  "番号付きの箇条書きを番号で表す",
		input: `<ol><li>一つ目</li><li>二つ目</li></ol>`,
		want:  "1. 一つ目\n2. 二つ目",
	},
	{
		// 親と子の間にスペースだけの行が入るのはライブラリの出力のまま。照合に響かないので直さない
		name:  "入れ子の箇条書きを字下げで表す",
		input: `<ul><li>親<ul><li>子</li></ul></li><li>次の親</li></ul>`,
		want:  "- 親\n  \n  - 子\n- 次の親",
	},
	{
		name:  "表を|で区切る",
		input: `<table><tr><th>列</th><th>意味</th></tr><tr><td>xmin</td><td>作ったトランザクション</td></tr></table>`,
		want:  "| 列 | 意味 |\n|---|---|\n| xmin | 作ったトランザクション |",
	},
	{
		name:  "図をaltの文で表す",
		input: `<p><img src="/a.png" alt="構成図"></p>`,
		want:  "[図: 構成図]",
	},
	{
		name:  "altのない図は[図]にする",
		input: `<p><img src="/a.png"></p>`,
		want:  "[図]",
	},
	{
		name:  "数式をTeXで表す",
		input: `<p>式は<math alttext="x^2"><mi>x</mi></math>になる</p>`,
		want:  "式は$x^2$になる",
	},
	{
		name:  "alttextのない数式は[数式]にする",
		input: `<p>式は<math><mi>x</mi></math>になる</p>`,
		want:  "式は[数式]になる",
	},

	// 消すもの
	{
		name:  "リンクは文字だけ残す",
		input: `<p><a href="https://example.com">リンク</a>の文</p>`,
		want:  "リンクの文",
	},
	{
		name:  "太字は文字だけ残す（strongとb）",
		input: `<p><strong>強い</strong>と<b>太い</b></p>`,
		want:  "強いと太い",
	},
	{
		name:  "斜体は文字だけ残す（emとi）",
		input: `<p><em>強調</em>と<i>斜体</i></p>`,
		want:  "強調と斜体",
	},
	{
		name:  "インラインのコードは文字だけ残す",
		input: `<p>変数 <code>xmin</code> を見る</p>`,
		want:  "変数 xmin を見る",
	},
	{
		name:  "記号の前に\\を付けない",
		input: `<p>a_b と 2*3 と [注] と # 記号</p>`,
		want:  "a_b と 2*3 と [注] と # 記号",
	},

	// 文のつながり
	{
		name:  "リンクや太字をはさんでも文が1行のまま",
		input: `<p>PostgreSQL は <a href="/mvcc">MVCC</a> を使って、読み取りが書き込みを<strong>待たない</strong>ようにしている。</p>`,
		want:  "PostgreSQL は MVCC を使って、読み取りが書き込みを待たないようにしている。",
	},
	{
		name:  "図をはさんでも文が1行のまま",
		input: `<p>図<img src="/a.png" alt="構成図">の説明</p>`,
		want:  "図[図: 構成図]の説明",
	},
	{
		name:  "brは改行1つにする",
		input: `<p>一行目<br>二行目</p>`,
		want:  "一行目\n二行目",
	},

	// 入れ子
	{
		name:  "見出しの中のリンクは文字だけ残す",
		input: `<h2>可視性の<a href="#a">判定</a></h2>`,
		want:  "## 可視性の判定",
	},
	{
		name:  "リンクで囲まれた図はaltの文で表す",
		input: `<p><a href="/a.png"><img src="/a.png" alt="構成図"></a></p>`,
		want:  "[図: 構成図]",
	},
	{
		name:  "箇条書きの中の太字は文字だけ残す",
		input: `<ul><li><strong>xmin</strong>：作ったトランザクション</li></ul>`,
		want:  "- xmin：作ったトランザクション",
	},

	// 文字参照
	{
		name:  "文字参照を元の文字に戻す",
		input: `<p>a &lt; b &amp;&amp; c &gt; d</p>`,
		want:  "a < b && c > d",
	},
	{
		name:  "インラインのコードの中の文字参照も元の文字に戻す",
		input: `<p>型は <code>List&lt;String&gt;</code> と書く</p>`,
		want:  "型は List<String> と書く",
	},
	{
		name:  "文字参照は1回だけ戻す",
		input: `<p>HTML では &amp;lt; と書くと &lt; になる</p>`,
		want:  "HTML では &lt; と書くと < になる",
	},

	// 改行しない空白（&nbsp;）。見た目がふつうの空白と同じなので、want にはふつうの空白だけを書く
	{
		name:  "文の途中の改行しない空白は、ふつうの空白になる",
		input: `<p>without making any timing assumptions&nbsp;[12].</p>`,
		want:  "without making any timing assumptions [12].",
	},
	{
		name:  "改行しない空白とふつうの空白が並んでいたら、空白1つになる",
		input: `<p>for a period of time.&nbsp; Retries &nbsp;allow clients</p>`,
		want:  "for a period of time. Retries allow clients",
	},
	{
		name:  "コードブロックの改行しない空白は、数を変えずにふつうの空白になる",
		input: "<pre><code>if ok {\n&nbsp;&nbsp;&nbsp;&nbsp;run()\n}</code></pre>",
		want:  "```\nif ok {\n    run()\n}\n```",
	},
	{
		name:  "図のaltの中の改行しない空白も、ふつうの空白になる",
		input: `<p><img src="a.png" alt="Figure&nbsp;1"></p>`,
		want:  "[図: Figure 1]",
	},
	{
		name:  "改行しない空白だけの段落は消える",
		input: `<p>前の段落</p><p>&nbsp;</p><p>次の段落</p>`,
		want:  "前の段落\n\n次の段落",
	},

	// 複数入りの文章
	{
		name: "見出し・段落・図・箇条書き・コードブロックが続く文章",
		input: "<h2>MVCC の仕組み</h2>\n" +
			"<p>PostgreSQL は <a href=\"/mvcc\">MVCC</a> を使い、読み取りが書き込みを<strong>待たない</strong>。</p>\n" +
			"<p><img src=\"/a.png\" alt=\"タプルの構成\"></p>\n" +
			"<h3>xmin と xmax</h3>\n" +
			"<ul>\n" +
			"  <li><code>xmin</code>：作ったトランザクション</li>\n" +
			"  <li><code>xmax</code>：消したトランザクション</li>\n" +
			"</ul>\n" +
			"<pre><code>SELECT xmin, xmax FROM t;</code></pre>\n" +
			"<p>見えるかどうかは<br>スナップショットで決まる。</p>",
		want: "## MVCC の仕組み\n" +
			"\n" +
			"PostgreSQL は MVCC を使い、読み取りが書き込みを待たない。\n" +
			"\n" +
			"[図: タプルの構成]\n" +
			"\n" +
			"### xmin と xmax\n" +
			"\n" +
			"- xmin：作ったトランザクション\n" +
			"- xmax：消したトランザクション\n" +
			"\n" +
			"```\n" +
			"SELECT xmin, xmax FROM t;\n" +
			"```\n" +
			"\n" +
			"見えるかどうかは\n" +
			"スナップショットで決まる。",
	},

	// 何もない文章（期待値は今のライブラリの出力のまま。版が変わって出力が変われば気づける）
	{
		name:  "何もない文章は空文字列になる",
		input: ``,
		want:  "",
	},
	{
		// 改行や前後の空白は HTML の決まりで変わるので、1行で前後に空白のない文章にする
		name:  "タグのない文章はそのまま残る",
		input: `PostgreSQL は MVCC を使い、読み取りが書き込みを待たない。`,
		want:  "PostgreSQL は MVCC を使い、読み取りが書き込みを待たない。",
	},
	{
		// HTML では改行も空白として扱われる
		name:  "タグのない文章の改行は空白1つになる",
		input: "一行目\n二行目",
		want:  "一行目 二行目",
	},
	{
		name:  "タグのない文章の前後の空白は消える",
		input: "  前後に空白  ",
		want:  "前後に空白",
	},
}

func TestToMarkdown(t *testing.T) {
	for _, tt := range toMarkdownTests {
		t.Run(tt.name, func(t *testing.T) {
			node, err := html.Parse(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("html.Parse: %v", err)
			}

			got, err := toMarkdown(node)
			if err != nil {
				t.Fatalf("toMarkdown: %v", err)
			}

			if got != tt.want {
				t.Fatalf("toMarkdown(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// nil は html.Parse からは作れず toMarkdownTests に入れられないので、別のテストにする。
// 呼ぶ側が nil の確認を忘れても、panic せずにエラーが返ることを確かめる。
func TestToMarkdownNil(t *testing.T) {
	got, err := toMarkdown(nil)
	if err == nil {
		t.Fatalf("toMarkdown(nil) = %q, nil, want error", got)
	}
}
