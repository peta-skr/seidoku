-- name: GetRegisteredArticle :one
SELECT
      a.id
    , a.title
    , a.source_url
    , a.content
    , a.questions_generated_at
    , a.questions_failure_reason
FROM
    articles a
INNER JOIN
    article_urls au
    ON  a.id = au.article_id
WHERE
    au.url = @url
;

-- name: GetArticleByFinalURL :one
SELECT
      id
    , title
    , source_url
    , questions_generated_at
    , questions_failure_reason
FROM
    articles
WHERE
    final_url = @final_url
;

-- name: GetArticle :one
SELECT
      id
    , title
    , source_url
    , questions_generated_at
    , questions_failure_reason
FROM
    articles
WHERE
    id = @id
;
