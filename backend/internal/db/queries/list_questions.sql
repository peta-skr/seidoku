-- name: ListQuestionsByArticle :many
-- 記事の問いを、記事の中での順番（position）の順に返す。要点と根拠は返さない。
SELECT
      id
    , body
FROM
    questions
WHERE
    article_id = @article_id
ORDER BY
    position
;
