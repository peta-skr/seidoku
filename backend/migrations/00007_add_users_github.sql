-- +goose Up
-- GitHub の ID とユーザー名。ログインした人が、前に来た人と同じかは、あとから変わらない github_id で見分ける。
-- この列を足す前からいる、フェーズ1の利用者では、どちらも NULL になる。NULL は、UNIQUE でも何行でも入る。
-- github_login は、UNIQUE にしない。ユーザー名はあとから変えられ、空いた名前を別の人が取ることがあるため。
ALTER TABLE users ADD COLUMN github_id bigint UNIQUE;
ALTER TABLE users ADD COLUMN github_login text;

-- +goose Down
ALTER TABLE users DROP COLUMN github_id;
ALTER TABLE users DROP COLUMN github_login;

