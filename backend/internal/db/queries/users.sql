-- name: UpsertUser :one
-- github_id の利用者がいなければ入れ、いれば github_login を新しいものに変える。どちらのときも、その利用者の id を返す。
-- 探すのと入れるのを、2つの SQL に分けない。分けると、初めての人が同時に2回ログインしたときに、
-- あとのほうが UNIQUE に引っかかって、ログインできなくなるため。
INSERT INTO
    users(
          github_id
        , github_login
    )
VALUES (
      @github_id::bigint
    , @github_login::text
)
ON CONFLICT (github_id) DO UPDATE SET github_login = EXCLUDED.github_login
RETURNING id
;