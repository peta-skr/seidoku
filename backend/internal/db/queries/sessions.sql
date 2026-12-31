-- name: InsertSession :exec
-- ログインの状態を1行入れる。同じハッシュの行がもうあれば、エラーになる。
-- 黙って飛ばすと、使えない印をブラウザに渡しても気づけないため。
INSERT INTO sessions(
      token_hash
    , user_id
    , expires_at
) VALUES (
      @token_hash
    , @user_id
    , @expires_at
);

-- name: GetSession :one
-- 印のハッシュが合い、期限が切れていない行を返す。印がないときと期限切れのときは、どちらも0行になる。
-- 今の時刻は、now() を使わずに Go から渡す。テストで時計を差し替えられるようにするため。
SELECT
      user_id
    , expires_at
FROM
    sessions
WHERE
    token_hash = @token_hash
    AND expires_at > @now
;

-- name: ExtendSession :execrows
-- 期限を、渡した日時に変える。期限切れかどうかは見ないので、GetSession で行が取れたあとに呼ぶ。
UPDATE sessions
SET
    expires_at = @expires_at
WHERE
    token_hash = @token_hash
;

-- name: DeleteSession :exec
-- 印1つ分の行を消す。同じ利用者の、ほかの端末のログインは残る。
DELETE FROM
    sessions
WHERE
    token_hash = @token_hash
;
