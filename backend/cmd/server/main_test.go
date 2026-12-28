package main

import "testing"

// 書き込む入り口を開けるのは、WRITES_OPEN が true のときだけであることを確かめる。
// テストケースの一覧は Issue #58 の12月28日のコメントにある。サブテストの名前の先頭の番号は、その一覧の番号。
func TestWritesOpen(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		// os.Getenv は、環境変数がないときも、空のときも "" を返す。なので、空の文字列で「ない」を確かめられる
		{"7 環境変数がないと、閉じる", "", false},
		{"8 true だと、開く", "true", true},
		{"9 false だと、閉じる", "false", false},
		{"9 大文字の TRUE だと、閉じる", "TRUE", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("WRITES_OPEN", tt.value)

			if got := writesOpen(); got != tt.want {
				t.Errorf("WRITES_OPEN=%q のとき writesOpen() = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}
