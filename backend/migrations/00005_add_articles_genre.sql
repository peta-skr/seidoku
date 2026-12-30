-- +goose Up
-- 記事のジャンル。問いを作るときに、LLM が決めた一覧から1つ選ぶ。
-- まだ問いを作っていない記事と、この列を足す前に問いを作った記事では、NULL になる。
-- 一覧はあとから増やすので、値を CHECK 制約で縛らない。一覧にある値かは、入れる前にアプリで確かめる。
ALTER TABLE articles ADD COLUMN genre text;

-- +goose Down
ALTER TABLE articles DROP COLUMN genre;
