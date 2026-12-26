-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid() -- ID
);

-- フェーズ1の利用者は1人だけなので、ここで入れておく。
-- 同じ ID が backend/internal/httpapi/user.go にもある。変えるときは両方を直す。
INSERT INTO users (id) VALUES ('00000000-0000-4000-8000-000000000001');

CREATE TABLE question_answers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- ID
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 答えを書いた利用者
    question_id uuid NOT NULL REFERENCES questions(id) ON DELETE RESTRICT, -- 答えた問い（答えがある問いは消せない）
    answer text NOT NULL, -- 書いた答え
    gave_up boolean NOT NULL, -- 答えが見つからず、要点を見て終えたか
    finished_at timestamptz NOT NULL DEFAULT now(), -- 読み終えた日時（「終える」を押した日時）
    UNIQUE(user_id, question_id),
    -- 要点を見て終えていない行は、答えが空（空白、タブ、改行、全角の空白だけを含む）でない
    CONSTRAINT question_answers_answer_required_check CHECK(
        gave_up OR btrim(answer, E' \t\n\r\u3000') <> ''
    )
);

-- +goose Down
DROP TABLE question_answers;

DROP TABLE users;
