// Package urlnorm は、同じ記事かどうかを比べるために URL を整える。
// 整え方とエラーにする URL は docs/data-model.md の「URL の整え方」に書いてある。
package urlnorm

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// trackingParams は、名前が完全に一致したら落とす追跡用のクエリ。
// 大文字と小文字は区別して比べる。utm_ で始まるものは前方一致で落とすので、ここには入れていない。
// 落とす名前を増やすときは、docs/data-model.md の「URL の整え方」も直す。
var trackingParams = []string{
	"fbclid",  // Facebook
	"gclid",   // Google 広告
	"dclid",   // Google 広告（ディスプレイ）
	"gbraid",  // Google 広告（iOS アプリ）
	"wbraid",  // Google 広告（iOS ウェブ）
	"msclkid", // Microsoft 広告
	"twclid",  // X（旧 Twitter）
	"igshid",  // Instagram
	"yclid",   // Yandex
	"mc_cid",  // Mailchimp
	"mc_eid",  // Mailchimp
	"_ga",     // Google アナリティクス
	"_gl",     // Google アナリティクス
}

// ErrInvalidURL は、整えられない URL を渡されたときに Normalize が返すエラー。
// Normalize が返すエラーはどれもこれを包んでいるので、呼ぶ側は errors.Is(err, ErrInvalidURL) で見分けられる。
var ErrInvalidURL = errors.New("urlnorm: 整えられない URL")

// Normalize は、rawURL を docs/data-model.md の「URL の整え方」に沿って整えた文字列を返す。
// 整えられない URL（空、http と https 以外のスキーム、ホストがない、クエリを読めない）は、ErrInvalidURL を包んだエラーを返す。
func Normalize(rawURL string) (string, error) {
	// url.Parse は空の文字列をエラーにしないので、先に弾く
	if rawURL == "" {
		return "", fmt.Errorf("%w: URL が空", ErrInvalidURL)
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("%w: URL を読めない: %w", ErrInvalidURL, err)
	}

	// スキーム：Parse が小文字にして返すので、比べるだけでよい。
	// スキームのない "example.com/a" は Scheme が空になり、ここで弾かれる
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("%w: スキームが http でも https でもない: %q", ErrInvalidURL, rawURL)
	}
	u.Scheme = "https"

	// ホスト：Parse は小文字にしないので自分でする。
	// u.Host はポートを含む（"example.com:443"）。Hostname() はポートを除いた部分
	if u.Hostname() == "" {
		return "", fmt.Errorf("%w: ホストがない: %q", ErrInvalidURL, rawURL)
	}
	host := strings.ToLower(u.Host)
	host = strings.TrimSuffix(host, ":443")
	host = strings.TrimSuffix(host, ":80")
	host = strings.TrimPrefix(host, "www.")
	u.Host = host

	// クエリ：ParseQuery は壊れたエスケープ（%zz）や ; を含むクエリをエラーにする
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", fmt.Errorf("%w: クエリを読めない: %w", ErrInvalidURL, err)
	}
	for name := range query {
		if strings.HasPrefix(name, "utm_") || slices.Contains(trackingParams, name) {
			delete(query, name)
		}
	}
	// Encode は名前の順に並べ、同じ名前の値は入力の順のまま並べる。
	// 何も残らなければ空文字列になり、String() は ? を付けない
	u.RawQuery = query.Encode()
	// "https://example.com/a?" のように ? だけあると ForceQuery が true になり、? が残る
	u.ForceQuery = false

	// パス：末尾の / を外す。ルートの "/" は "" になり、String() は "https://example.com" を返す。
	// RawPath はパスにエスケープ（%2F など）があるときだけ入る。Path とずれないよう両方から外す
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawPath = strings.TrimSuffix(u.RawPath, "/")

	// フラグメント
	u.Fragment = ""
	u.RawFragment = ""

	return u.String(), nil
}
