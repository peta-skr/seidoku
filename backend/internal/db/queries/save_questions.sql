-- name: MarkQuestionsGenerated :execrows
-- 記事に「問いを作った日時」を入れる。問いを作れなかったときは、理由も一緒に入れる（作れたときは NULL を渡す）。
-- 問いを作れたときは、ジャンルも一緒に入れる（決まらなかったときは NULL を渡す）。
-- 日時がもう入っている記事には、何も入れない。入った行の数（1 か 0）を返す。
-- 0 のときは、日時がもう入っているか、記事がないかのどちらか。呼ぶ側が ArticleExists で見分ける。
--
-- 同じ記事に同時に2つ来ても、あとから来たほうは、先のほうが終わるまでこの UPDATE で待つ。
-- 先のほうがコミットすると、日時が入った行を見て 0 を返す。
UPDATE articles
SET
      questions_generated_at = now()
    , questions_failure_reason = sqlc.narg('failure_reason')
    , genre = sqlc.narg('genre')
WHERE
    id = @id
    AND questions_generated_at IS NULL
;

-- name: ArticleExists :one
SELECT EXISTS (
    SELECT 1 FROM articles WHERE id = @id
);

-- name: InsertQuestion :one
INSERT INTO questions(
      article_id
    , position
    , body
) VALUES (
      @article_id
    , @position
    , @body
) RETURNING id;

-- name: InsertKeyPoint :one
INSERT INTO key_points(
      question_id
    , position
    , body
) VALUES (
      @question_id
    , @position
    , @body
) RETURNING id;

-- name: InsertEvidenceQuote :one
INSERT INTO evidence_quotes(
      question_id
    , quote
    , heading
) VALUES (
      @question_id
    , @quote
    , @heading
) RETURNING id;

-- name: InsertEvidenceKeyPoint :exec
-- 引用と要点の結び付きを入れる。引用と要点が同じ問いのものでなければ、複合 FK で断られる。
INSERT INTO evidence_key_points(
      question_id
    , evidence_quote_id
    , key_point_id
) VALUES (
      @question_id
    , @evidence_quote_id
    , @key_point_id
);
