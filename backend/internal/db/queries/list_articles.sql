-- name: ListArticlesWithQuestions :many
-- 問いがある記事を、ジャンルと問いの数を付けて、新しく登録した順に返す。ジャンルがまだない記事では、genre が NULL になる。
--
-- 問いと INNER JOIN するので、問いが1つもない記事（まだ作っていない、作れなかった）は返らない。
--
-- fetched_at は、記事を最初に登録したときに入り、同じ記事を登録し直しても変わらない。
-- 日時が同じ記事は ID で並べる。読むたびに並びが変わらないようにするためで、ID の順に意味はない。
SELECT
      a.id
    , a.title
    , a.source_url
    , a.genre
    , count(*) AS question_count
FROM
    articles a
INNER JOIN
    questions q
    ON  q.article_id = a.id
GROUP BY
    a.id
ORDER BY
      a.fetched_at DESC
    , a.id
;
