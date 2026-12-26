package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peta-skr/seidoku/backend/internal/db"
	"github.com/peta-skr/seidoku/backend/internal/testdb"
)

type testData struct {
	finalURL               string
	title                  string
	content                string
	contentHash            string
	questionsGeneratedAt   time.Time
	questionsFailureReason pgtype.Text
	articleURL             string
}

func TestGetRegisteredArticle(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// 記事 A は、入力された URL（articleURL）と final_url をわざと変えてある。
	// 転送された記事を、入力された URL から引けることを確かめるため。
	articleA := testData{
		finalURL:               "https://example.com/articles/go-context",
		title:                  "Go の context を理解する",
		content:                "本文A",
		contentHash:            "hash-a",
		questionsGeneratedAt:   time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC),
		questionsFailureReason: pgtype.Text{String: "", Valid: false},
		articleURL:             "https://example.com/go-context",
	}
	articleB := testData{
		finalURL:               "https://example.com/articles/short-note",
		title:                  "短いメモ",
		content:                "本文B",
		contentHash:            "hash-b",
		questionsGeneratedAt:   time.Date(2026, 11, 29, 11, 0, 0, 0, time.UTC),
		questionsFailureReason: pgtype.Text{String: "根拠のある問いが2問に満たなかった", Valid: true},
		articleURL:             "https://example.com/articles/short-note",
	}

	// どのケースでも A と B の両方を入れておく。行が1つしかないと、
	// WHERE が抜けていてもテストが通ってしまうため。
	idA := insertArticle(t, ctx, pool, articleA)
	idB := insertArticle(t, ctx, pool, articleB)

	q := db.New(pool)

	tests := []struct {
		name  string // 何を確かめるケースか。失敗したときの表示に出る
		input string
		want  db.GetRegisteredArticleRow
	}{
		{
			name:  "表にあるURL",
			input: "https://example.com/go-context",
			want: db.GetRegisteredArticleRow{
				ID:                     idA,
				Title:                  "Go の context を理解する",
				QuestionsGeneratedAt:   pgtype.Timestamptz{Valid: true, Time: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)},
				QuestionsFailureReason: pgtype.Text{String: "", Valid: false},
			},
		},
		{
			name:  "問いを作れなかった記事",
			input: "https://example.com/articles/short-note",
			want: db.GetRegisteredArticleRow{
				ID:                     idB,
				Title:                  "短いメモ",
				QuestionsGeneratedAt:   pgtype.Timestamptz{Valid: true, Time: time.Date(2026, 11, 29, 11, 0, 0, 0, time.UTC)},
				QuestionsFailureReason: pgtype.Text{String: "根拠のある問いが2問に満たなかった", Valid: true},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := q.GetRegisteredArticle(ctx, tt.input)
			if err != nil {
				t.Fatalf("GetRegisteredArticle(%q) returned error: %v", tt.input, err)
			}

			// struct ごと == で比べない。時刻は同じ瞬間でもタイムゾーンの持ち方が
			// 違うと == で一致しないので、Equal で比べる。
			if got.ID != tt.want.ID ||
				got.Title != tt.want.Title ||
				got.QuestionsGeneratedAt.Valid != tt.want.QuestionsGeneratedAt.Valid ||
				!got.QuestionsGeneratedAt.Time.Equal(tt.want.QuestionsGeneratedAt.Time) ||
				got.QuestionsFailureReason != tt.want.QuestionsFailureReason {
				t.Errorf("GetRegisteredArticle(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
		})
	}

	errTests := []struct {
		name  string // 何を確かめるケースか。失敗したときの表示に出る
		input string
	}{
		{
			name:  "表にないURL",
			input: "https://example.com/not-registered",
		},
	}

	for _, tt := range errTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := q.GetRegisteredArticle(ctx, tt.input)
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("GetRegisteredArticle(%q) error = %v, want pgx.ErrNoRows", tt.input, err)
			}
		})
	}
}

// insertArticle は、記事の行と、入力された URL の行を入れて、記事の id を返す。
// source_url には、final_url と同じ値を入れる。ここを使うテストは、source_url を見ないため。
func insertArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testData) pgtype.UUID {
	t.Helper()

	var id pgtype.UUID
	err := pool.QueryRow(ctx,
		"INSERT INTO articles (final_url, source_url, title, content, content_hash, questions_generated_at, questions_failure_reason) VALUES ($1, $1, $2, $3, $4, $5, $6) RETURNING id",
		data.finalURL, data.title, data.content, data.contentHash, data.questionsGeneratedAt, data.questionsFailureReason,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert article: %v", err)
	}

	_, err = pool.Exec(ctx, "INSERT INTO article_urls (url, article_id) VALUES ($1, $2)", data.articleURL, id)
	if err != nil {
		t.Fatalf("insert article_url: %v", err)
	}

	return id
}
