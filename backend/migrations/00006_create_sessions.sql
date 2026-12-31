-- +goose Up
-- ログインの状態。1行が、1つの端末での1回のログインにあたる。同じ利用者が何行も持てる。
-- 最後に期限を延ばした日時は、expires_at から30日を引けば分かるので、列を持たない。
CREATE TABLE sessions (
    token_hash text PRIMARY KEY, -- ブラウザに Cookie で渡す印のハッシュ（印そのものは入れない）
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- ログインした利用者
    expires_at timestamptz NOT NULL -- 期限（この日時になったら断る）
);

-- +goose Down
DROP TABLE sessions;
