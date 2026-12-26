-- name: InsertArticle :exec
-- final_url が同じ記事がもうあれば、何も入れない。エラーにもならない。
-- 入った行でも前からあった行でも同じ形で取れるよう、RETURNING は使わず、呼ぶ側が GetArticleByFinalURL で引く。
INSERT INTO articles(
      final_url
    , source_url
    , title
    , content
    , content_hash
) VALUES (
      @final_url
    , @source_url
    , @title
    , @content
    , @content_hash
) ON CONFLICT (final_url) DO NOTHING;

-- name: InsertArticleURL :execrows
-- url がもうあれば、何も入れない。入った行の数（1 か 0）を返す。
INSERT INTO article_urls(
      url
    , article_id
) VALUES (
      @url
    , @article_id
) ON CONFLICT (url) DO NOTHING;
