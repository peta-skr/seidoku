package article

import (
	"bytes"
	"net/url"
	"slices"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/go-shiori/dom"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// extractArticle は、ページの HTML から、記事の題と本文を取り出す。
// 本文を見つけられなかったときは、エラーではなく、Node が nil の Article を返す。
//
// go-readability にそのまま渡すと、本文の見出しが消えることがあるので、
// 渡す前に protectHeadings で見出しを整え、受け取ったあとに restoreHeadings で戻す。
func extractArticle(data []byte, pageURL *url.URL) (readability.Article, error) {
	// html.Parse ではなく dom.Parse を使う。文字コードを調べて UTF-8 に直してから読むので、
	// Shift_JIS などのページも文字化けしない。readability.FromReader も、中でこれを使っている
	doc, err := dom.Parse(bytes.NewReader(data))
	if err != nil {
		return readability.Article{}, err
	}

	protectHeadings(doc)

	// doc はこのあと使わないので、写しを作らずに、そのまま書き換えさせる
	parser := readability.NewParser()
	article, err := parser.ParseAndMutate(doc, pageURL)
	if err != nil {
		return readability.Article{}, err
	}

	if article.Node != nil {
		restoreHeadings(article.Node)
	}
	return article, nil
}

// headingMark は、protectHeadings が h2 から h3 に変えた見出しに付ける印。
// もとから h3 だった見出しと見分けて、restoreHeadings で h2 に戻すために使う。
const headingMark = "data-seidoku-h2"

// protectHeadings は、doc の見出しを、go-readability に消されない形に整える。
//
// go-readability（v2.1.3）は、次の2つの決まりで見出しを消す。設定では止められない。
//   - class か id に、header や comment などの語が入った部品を、飾りとみなして消す。
//     Zenn は見出しの文字を id にも入れるので、「Access-Control-Allow-Headers」のような見出しが当たる。
//     そこで、見出しから class と id を外す
//   - 題と似た h1 と h2 を消す。英数字だけで比べるので、日本語の記事では、
//     題と同じ英単語が入っているだけで似ているとみなされる。そこで、h2 を h3 に変えて、比べられないようにする
//
// h1 の段は変えない。ページの題はふつう h1 なので、今までどおり消えてほしいため。
func protectHeadings(doc *html.Node) {
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.DataAtom {
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		default:
			continue
		}

		n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
			return a.Key == "class" || a.Key == "id"
		})

		if n.DataAtom == atom.H2 {
			n.Data, n.DataAtom = "h3", atom.H3
			n.Attr = append(n.Attr, html.Attribute{Key: headingMark})
		}
	}
}

// restoreHeadings は、protectHeadings が h3 に変えた見出しを、h2 に戻す。
func restoreHeadings(node *html.Node) {
	for n := range node.Descendants() {
		i := slices.IndexFunc(n.Attr, func(a html.Attribute) bool { return a.Key == headingMark })
		if i < 0 {
			continue
		}
		n.Data, n.DataAtom = "h2", atom.H2
		n.Attr = slices.Delete(n.Attr, i, i+1)
	}
}
