// 整え方の境目（クエリが全部落ちたとき、同じ名前のクエリ、パスの大文字、ホストのない URL など）は、
// docs/data-model.md の「URL の整え方」で決めた内容をケースにしている。
package urlnorm_test

import (
	"errors"
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/urlnorm"
)

// 整えられる URL。入力と、期待する結果を1行ずつ並べる（テーブル駆動テスト）。
func TestNormalize(t *testing.T) {
	tests := []struct {
		name  string // 何を確かめるケースか。失敗したときの表示に出る
		input string
		want  string
	}{
		{
			name:  "スキームとホストを小文字にする",
			input: "HTTPS://Example.COM/a",
			want:  "https://example.com/a",
		},
		{
			name:  "フラグメントを落とす",
			input: "https://example.com/a#section",
			want:  "https://example.com/a",
		},
		{
			name:  "ホストの先頭のwww.を外す",
			input: "https://www.example.com",
			want:  "https://example.com",
		},
		{
			name:  "パスの末尾の `/` を外す",
			input: "https://example.com/a/",
			want:  "https://example.com/a",
		},
		{
			name:  "パスの末尾の `/` を外す（ルートも）",
			input: "https://example.com/",
			want:  "https://example.com",
		},
		{
			name:  "パスの大文字と小文字はそのまま残す",
			input: "HTTPS://Example.COM/Articles/Go",
			want:  "https://example.com/Articles/Go",
		},
		// クエリ
		{
			name:  "追跡用のクエリだけなら?ごと消える",
			input: "https://example.com/a?utm_source=x",
			want:  "https://example.com/a",
		},
		{
			name:  "追跡用と意味のあるクエリが混ざっていたら追跡用だけ消える",
			input: "https://example.com/a?p=123&utm_source=x",
			want:  "https://example.com/a?p=123",
		},
		{
			name:  "一覧の名前のクエリを消す",
			input: "https://example.com/a?fbclid=abc",
			want:  "https://example.com/a",
		},
		{
			name:  "意味のある名前のクエリは残す",
			input: "https://example.com/a?ref=top",
			want:  "https://example.com/a?ref=top",
		},
		{
			name:  "クエリを名前の順に並べる",
			input: "https://example.com/a?b=2&a=1",
			want:  "https://example.com/a?a=1&b=2",
		},
		{
			// utm には _ がなく、_gac は _ga と完全一致しない
			name:  "前方一致で落とすのはutm_だけ",
			input: "https://example.com/a?utm=1&_gac=1",
			want:  "https://example.com/a?_gac=1&utm=1",
		},
		{
			name:  "ルートの/とクエリが同時にあるときは/だけ外す",
			input: "https://example.com/?p=1",
			want:  "https://example.com?p=1",
		},
		{
			name:  "?だけが付いていたら?を消す",
			input: "https://example.com/a?",
			want:  "https://example.com/a",
		},
		{
			name:  "同じ名前のクエリは値の順を入力のまま保つ",
			input: "https://example.com/a?b=1&a=2&a=1",
			want:  "https://example.com/a?a=2&a=1&b=1",
		},
		{
			name:  "クエリの名前は大文字と小文字を区別するのでUTM_SOURCEは落とさない",
			input: "https://example.com/a?UTM_SOURCE=x",
			want:  "https://example.com/a?UTM_SOURCE=x",
		},
		{
			name:  "クエリはエンコードし直す",
			input: "https://example.com/a?q=a%20b",
			want:  "https://example.com/a?q=a+b",
		},
		{
			name:  "ポートは削除する(HTTPS)",
			input: "https://example.com:443/a",
			want:  "https://example.com/a",
		},
		{
			name:  "ポートは削除する(HTTP)",
			input: "http://example.com:80/a",
			want:  "https://example.com/a",
		},
	}

	for _, tt := range tests {
		// t.Run でケースごとに名前を付けると、失敗したケースだけが表示される
		t.Run(tt.name, func(t *testing.T) {
			got, err := urlnorm.Normalize(tt.input)
			if err != nil {
				// Fatalf は、このケースをここで打ち切る。got が空のまま比べても意味がないため
				t.Fatalf("Normalize(%q) returned error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("Normalize(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// エラーにする URL。期待する結果がないので、表を分けている。
// どのエラーも ErrInvalidURL を包んでいて、呼ぶ側が errors.Is で見分けられることも確かめる。
func TestNormalizeError(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "空の文字列", input: ""},
		{name: "スキームなしの文字列", input: "example.com/a"},
		{name: "httpsとhttp以外はエラー", input: "ftp://example.com/a"},
		{name: "javascriptのスキーム", input: "javascript:alert(1)"},
		{name: "ホストがなくパスだけある", input: "https:///a"},
		{name: "ホストもパスもない", input: "https://"},
		{name: "クエリに壊れたエスケープがある", input: "https://example.com/a?a=%zz"},
		{name: "クエリに;がある", input: "https://example.com/a?a=1;b=2"},
		{name: "パスに壊れたエスケープがある", input: "https://example.com/%zz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := urlnorm.Normalize(tt.input)
			if err == nil {
				t.Fatalf("Normalize(%q) = %q, want error", tt.input, got)
			}
			if !errors.Is(err, urlnorm.ErrInvalidURL) {
				t.Errorf("Normalize(%q) error = %v, want errors.Is(err, urlnorm.ErrInvalidURL)", tt.input, err)
			}
		})
	}
}
