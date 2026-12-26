-- name: ListKeyPointsByArticle :many
-- 記事の全部の問いの、要点と根拠の引用を返す。1行が、要点1つと、それを支える引用1つの組みになる。
-- 引用が2つある要点は2行になり、2つの要点を支える引用は、要点ごとに1回ずつ出る。
--
-- 問いの順番、要点の順番に並べるので、同じ問いの行、同じ要点の行は、続けて並ぶ。
-- 引用には順番がないので、ID で並べる。読むたびに並びが変わらないようにするためで、並びに意味はない。
--
-- 引用のない要点は返らない。どの要点にも引用があることは、保存する前の検証で確かめてある。
SELECT
      q.id AS question_id
    , kp.id AS key_point_id
    , kp.body
    , eq.quote
    , eq.heading
FROM
    questions q
INNER JOIN
    key_points kp
    ON  kp.question_id = q.id
INNER JOIN
    evidence_key_points ekp
    ON  ekp.key_point_id = kp.id
INNER JOIN
    evidence_quotes eq
    ON  eq.id = ekp.evidence_quote_id
WHERE
    q.article_id = @article_id
ORDER BY
      q.position
    , kp.position
    , eq.id
;
