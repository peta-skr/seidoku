package article

import (
	"errors"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"golang.org/x/net/html"
)

// markdownConverter は toMarkdown が使う変換器。
// ライブラリの README によると複数の goroutine から同時に使ってよいので、パッケージで1つだけ作る。
var markdownConverter = newMarkdownConverter()

// toMarkdown は本文の HTML を、問いの生成に渡す Markdown 風の文字列にする。
// 見出し・箇条書き・表・コードブロックは Markdown の形で残し、リンクや太字などの飾りは文字だけにする。
// 改行しない空白（&nbsp;）は、ふつうの空白にする。
//
// node が nil のときはエラーを返す。go-readability が本文を見つけられなかったときに nil になるが、
// それを「本文が見つからなかった」理由に変えるのは呼ぶ側の役目で、ここでのエラーは呼ぶ側が確かめ忘れたときのため。
// 変換の途中で node の木を書き換える（不要な要素を消し、空白を直してまとめる）ので、呼んだあとの node は使わないこと。
func toMarkdown(node *html.Node) (string, error) {
	// ライブラリに nil を渡すと panic するので、渡す前に止める
	if node == nil {
		return "", errors.New("toMarkdown: node が nil")
	}

	replaceNoBreakSpaces(node)

	md, err := markdownConverter.ConvertNode(node)
	if err != nil {
		return "", err
	}
	return string(md), nil
}

// noBreakSpace は、改行しない空白（HTML の &nbsp;）。見た目はふつうの空白と同じだが、別の文字。
const noBreakSpace = "\u00A0"

// replaceNoBreakSpaces は、node の中の文字と属性の値にある改行しない空白を、ふつうの空白に置き換える。
//
// LLM は、本文を引用するときに、改行しない空白をふつうの空白に変えて写すことがある。
// 引用の照合は、この2つの空白を別の文字として扱うので、本文に残しておくと、正しい引用でも合わなくなる。
//
// 変換した後の文字列ではなく、変換する前の木を直す。ふつうの空白と並んでいるときに、
// ライブラリが空白を1つにまとめる処理に、いっしょに乗せるため。
func replaceNoBreakSpaces(node *html.Node) {
	for n := range node.Descendants() {
		if n.Type == html.TextNode {
			n.Data = strings.ReplaceAll(n.Data, noBreakSpace, " ")
		}
		// 図の alt と数式の alttext は、属性の値が本文に出る
		for i := range n.Attr {
			n.Attr[i].Val = strings.ReplaceAll(n.Attr[i].Val, noBreakSpace, " ")
		}
	}
}

func newMarkdownConverter() *converter.Converter {
	conv := converter.NewConverter(
		// * や _ などの前に \ を入れない。問いの根拠の引用を本文と照合するので、本文にない文字を足さない
		converter.WithEscapeMode(converter.EscapeModeDisabled),
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
			// セルの幅をそろえるための空白を入れない
			table.NewTablePlugin(table.WithCellPaddingBehavior(table.CellPaddingBehaviorMinimal)),
		),
	)

	// PriorityEarly で登録すると、同じ要素に対する commonmark プラグインの処理より先に呼ばれる。
	// ここで RenderSuccess を返した要素は、commonmark プラグインでは処理されない。
	// code でここに来るのは文中のコードだけ。<pre> の中のコードブロックは、commonmark プラグインが
	// <pre> ごと処理して中の文字を直接集め、子をたどらないので、ここは呼ばれずに ``` で囲まれる
	for _, tag := range []string{"a", "strong", "b", "em", "i", "code"} {
		conv.Register.RendererFor(tag, converter.TagTypeInline, renderChildrenOnly, converter.PriorityEarly)
	}
	conv.Register.RendererFor("img", converter.TagTypeInline, renderImage, converter.PriorityEarly)
	conv.Register.RendererFor("math", converter.TagTypeInline, renderMath, converter.PriorityEarly)
	conv.Register.RendererFor("br", converter.TagTypeInline, renderLineBreak, converter.PriorityEarly)

	// base プラグインは、本文の < と > を必ず &lt; と &gt; に置き換える（外すオプションはない）。
	// 最後に &lt; を < に戻すと、もともと本文に「&lt;」と書かれていた箇所まで戻ってしまう。
	// そこで base より先に < と > を別の文字へ逃がし、すべての処理が終わってから戻す
	conv.Register.TextTransformer(func(_ converter.Context, content string) string {
		return hideAngleBrackets.Replace(content)
	}, converter.PriorityEarly)
	conv.Register.PostRenderer(func(_ converter.Context, result []byte) []byte {
		return []byte(restoreAngleBrackets.Replace(string(result)))
	}, converter.PriorityLate)

	return conv
}

// 本文の < と > を逃がしておく文字。Unicode の私用領域（U+E000 から）の文字で、普通の文章には出てこない。
// もし本文にこの2文字が入っていたら、< と > に変わってしまう。
const (
	ltPlaceholder = "\uE000"
	gtPlaceholder = "\uE001"
)

var (
	hideAngleBrackets    = strings.NewReplacer("<", ltPlaceholder, ">", gtPlaceholder)
	restoreAngleBrackets = strings.NewReplacer(ltPlaceholder, "<", gtPlaceholder, ">")
)

// renderChildrenOnly は、要素の記号（リンクの [](URL)、太字の **、文中のコードの ` など）を付けずに中身の文字だけを出す。
func renderChildrenOnly(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	ctx.RenderChildNodes(ctx, w, n)
	return converter.RenderSuccess
}

// renderImage は、図を alt の文で表す。alt がなければ [図] だけを残し、図があったことは分かるようにする。
func renderImage(_ converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	alt := strings.TrimSpace(attr(n, "alt"))
	if alt == "" {
		w.WriteString("[図]")
	} else {
		w.WriteString("[図: " + alt + "]")
	}
	return converter.RenderSuccess
}

// renderMath は、数式を alttext の TeX で表す。alttext がなければ [数式] だけを残す。
func renderMath(_ converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	tex := strings.TrimSpace(attr(n, "alttext"))
	if tex == "" {
		w.WriteString("[数式]")
	} else {
		w.WriteString("$" + tex + "$")
	}
	return converter.RenderSuccess
}

// renderLineBreak は、<br> を改行1つにする。commonmark プラグインのままだと、行末に空白2つ（Markdown の強制改行）が付く。
func renderLineBreak(_ converter.Context, w converter.Writer, _ *html.Node) converter.RenderStatus {
	w.WriteString("\n")
	return converter.RenderSuccess
}

// attr は、n の属性 key の値を返す。属性がなければ空文字列を返す。
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
