-- +goose Up
-- フェーズ1の、ただ1人の利用者を消す。答えは、ログインした人のものとして残すようになったため。
-- この利用者の答えも、一緒に消える（ON DELETE CASCADE）。
DELETE FROM users WHERE id = '00000000-0000-4000-8000-000000000001';

-- 残っている利用者は、全員 GitHub でログインした人なので、どちらも必ずある。
ALTER TABLE users ALTER COLUMN github_id SET NOT NULL;
ALTER TABLE users ALTER COLUMN github_login SET NOT NULL;

-- +goose Down
ALTER TABLE users ALTER COLUMN github_login DROP NOT NULL;
ALTER TABLE users ALTER COLUMN github_id DROP NOT NULL;

-- 利用者は戻すが、消えた答えは戻らない。
INSERT INTO users (id) VALUES ('00000000-0000-4000-8000-000000000001');
