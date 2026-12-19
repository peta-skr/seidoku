-- +goose Up
-- 元の記事を開くための URL。取得したときの URL を、整える前の形で持つ。
-- final_url は、同じ記事かを比べるために整えてあり、そのままでは開けないことがある。
ALTER TABLE articles ADD COLUMN source_url text;

-- 前からある行は、整える前の値を残していないので、final_url を写す。
UPDATE articles SET source_url = final_url;

ALTER TABLE articles ALTER COLUMN source_url SET NOT NULL;

-- +goose Down
ALTER TABLE articles DROP COLUMN source_url;
