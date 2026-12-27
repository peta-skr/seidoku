-- name: ListAnswersByArticle :many
-- 利用者が記事の問いに書いた答えを、記事の中での問いの順に返す。
-- 答えは「終える」を押したときに全部まとめて入るので、まだ読み終えていない記事では0行になる。
SELECT
      qa.question_id
    , qa.answer
    , qa.gave_up
    , qa.finished_at
FROM
    question_answers qa
INNER JOIN
    questions q
    ON  q.id = qa.question_id
WHERE
    qa.user_id = @user_id
AND q.article_id = @article_id
ORDER BY
    q.position
;
