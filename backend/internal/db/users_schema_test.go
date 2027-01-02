package db_test

import (
	"testing"

	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

// 16（Issue #66 の PR 3）フェーズ1の利用者が消え、GitHub の ID のない利用者は作れなくなったことを確かめる。
func TestUsersRequireGithubAccount(t *testing.T) {
	pool := testdb.New(t)
	ctx := t.Context()

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if count != 0 {
		t.Errorf("マイグレーションを当てたあとの利用者 = %d, want 0", count)
	}

	for _, query := range []string{
		"INSERT INTO users DEFAULT VALUES",
		"INSERT INTO users (github_id) VALUES (1)",
		"INSERT INTO users (github_login) VALUES ('test')",
	} {
		if _, err := pool.Exec(ctx, query); err == nil {
			t.Errorf("%s が通った, want エラー", query)
		}
	}
}
