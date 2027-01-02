package article

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// ErrPageNotAllowed は、登録できるページではないので、取得も登録もしなかった。errors.Is で見分ける。
var ErrPageNotAllowed = errors.New("article: page not allowed")

// articlePages は、だれでも登録できるページの一覧。サイトの名前と、記事のページのパスの形で決める。
// サイトを足すときは、規約を確かめてから、ここに足す。登録のページ（frontend/src/app/register/page.tsx）と、断るときの文も直す。
//
// Qiita は、まだ入れない。ページを直接取りに行くことを認めていないので、公式の API から取れるようにしてから足す
var articlePages = []struct {
	host string
	path *regexp.Regexp
}{
	// 例：/名前/articles/abc123。トピックの一覧、利用者のページ、本、スクラップは、合わない
	{"zenn.dev", regexp.MustCompile(`^/[A-Za-z0-9_-]+/articles/[A-Za-z0-9_-]+/?$`)},
}

// isArticlePage は、u が、だれでも登録できる記事のページなら true を返す。
//
// サイトの名前は、全体が同じかで比べる。「含む」や「終わりが同じ」で比べると、zenn.dev.evil.example や evilzenn.dev を通してしまう。
// パスは、エスケープを戻す前の形で見る。%2F や .. で、別のページを指す URL を通さないため。
func isArticlePage(u *url.URL) bool {
	// https://文字@zenn.dev/ の形は、ブラウザから写した URL ではない
	if u.User != nil {
		return false
	}

	for _, page := range articlePages {
		if strings.EqualFold(u.Host, page.host) && page.path.MatchString(u.EscapedPath()) {
			return true
		}
	}
	return false
}
