-- +goose Up
-- LLM を呼んだ記録。1行が、1回の呼び出しにあたる。1人が1日に呼んだ回数と、全員で1か月に呼んだ回数を、ここから数える。
-- 呼ぶ直前に入れるので、問いを作れなかった回も残る。
CREATE TABLE llm_calls (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid REFERENCES users(id) ON DELETE SET NULL, -- 記事を登録した利用者。利用者を消すと NULL になり、回数だけが残る
    called_at timestamptz NOT NULL -- 呼んだ日時
);

-- +goose Down
DROP TABLE llm_calls;
