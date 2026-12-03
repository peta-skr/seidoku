-- name: InsertArticle :one
INSERT INTO articles(
      final_url
    , title
    , content
    , content_hash
) VALUES (
      @final_url
    , @title
    , @content
    , @content_hash
) RETURNING id, title, questions_generated_at, questions_failure_reason;

-- name: InsertArticleURL :exec
INSERT INTO article_urls(
      url
    , article_id
) VALUES (
      @url
    , @article_id
);
