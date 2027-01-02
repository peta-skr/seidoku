package main

import "testing"

// 戻ってくる URL から、よそのサイトかを見分けるのに使うサイトの場所を取り出せることを確かめる。
func TestOriginOf(t *testing.T) {
	tests := []struct {
		url     string
		want    string
		wantErr bool
	}{
		{"https://seidoku.example/api/login/callback", "https://seidoku.example", false},
		// 手元では、ポートまで含めて1つのサイトになる
		{"http://localhost:3000/api/login/callback", "http://localhost:3000", false},
		{"/api/login/callback", "", true},
		{"localhost:3000/api/login/callback", "", true},
	}
	for _, tt := range tests {
		got, err := originOf(tt.url)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("originOf(%q) = %q, %v, want %q, エラー = %t", tt.url, got, err, tt.want, tt.wantErr)
		}
	}
}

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

// 月の上限を、環境変数から決めることを確かめる。
// テストケースの一覧は Issue #66 の1月2日のコメント（PR 4）にある。14 は、その一覧の番号。
func TestMonthlyCallLimit(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    int64
		wantErr bool
	}{
		{"14 環境変数がなければ、1400回", "", 1400, false},
		{"14 環境変数の回数になる", "500", 500, false},
		{"14 0 なら、だれも登録できない", "0", 0, false},
		{"14 数字でなければ、エラー", "1400回", 0, true},
		{"14 負の数なら、エラー", "-1", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MONTHLY_LLM_CALL_LIMIT", tt.value)

			got, err := monthlyCallLimit()
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("monthlyCallLimit() = %d, %v, want %d, エラー = %t", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

// 運営者の GitHub の ID を、環境変数から読むことを確かめる。17 は、上と同じ一覧の番号。
func TestAdminGitHubID(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    int64
		wantErr bool
	}{
		{"17 環境変数がなければ、運営者はいない", "", 0, false},
		{"環境変数の ID になる", "12345", 12345, false},
		{"ユーザー名を書いたら、エラー", "octocat", 0, true},
		{"0 なら、エラー", "0", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ADMIN_GITHUB_ID", tt.value)

			got, err := adminGitHubID()
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("adminGitHubID() = %d, %v, want %d, エラー = %t", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
