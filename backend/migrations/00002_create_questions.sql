-- +goose Up
CREATE TABLE questions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- ID
    article_id uuid NOT NULL REFERENCES articles(id) ON DELETE CASCADE, -- 問いを作った記事
    position int NOT NULL CHECK(position > 0), -- 記事の中での順番（1始まり）
    body text NOT NULL, -- 問いの文
    UNIQUE(article_id, position)
);

CREATE TABLE key_points (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- ID
    question_id uuid NOT NULL REFERENCES questions(id) ON DELETE CASCADE, -- 要点が付く問い
    position int NOT NULL CHECK(position > 0), -- 問いの中での順番（1始まり。根拠の supports がこの番号で指す）
    body text NOT NULL, -- 要点の文
    UNIQUE(question_id, position),
    UNIQUE(question_id, id) -- 複合 FK の参照先にするため（id は PK なので、重複を防ぐ役目はない）
);

CREATE TABLE evidence_quotes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- ID
    question_id uuid NOT NULL REFERENCES questions(id) ON DELETE CASCADE, -- 引用が付く問い
    quote text NOT NULL, -- 本文からの引用
    heading text NOT NULL DEFAULT '', -- 引用がある位置の見出し（ないときは空文字）
    UNIQUE(question_id, id) -- 複合 FK の参照先にするため（id は PK なので、重複を防ぐ役目はない）
);

CREATE TABLE evidence_key_points (
    question_id uuid NOT NULL, -- 引用と要点が付く問い（複合 FK の一部）
    evidence_quote_id uuid NOT NULL, -- 根拠の引用
    key_point_id uuid NOT NULL, -- 引用が支える要点
    PRIMARY KEY(
        evidence_quote_id, key_point_id
    ),
    -- 複合 FK を2本張り、引用と要点が同じ問いのものでなければ行を入れられないようにする
    FOREIGN KEY (question_id, evidence_quote_id)
        REFERENCES evidence_quotes (question_id, id) ON DELETE CASCADE,
    FOREIGN KEY (question_id, key_point_id)
        REFERENCES key_points (question_id, id) ON DELETE CASCADE
);

CREATE INDEX evidence_key_points_key_point_id_idx
    ON evidence_key_points (key_point_id);

-- +goose Down
DROP TABLE evidence_key_points;

DROP TABLE evidence_quotes;

DROP TABLE key_points;

DROP TABLE questions;
