# backend

seidoku の API サーバー（Go）。構成と道具を選んだ理由は [ADR 0002](../docs/adr/0002-repository-and-backend-tools.md) にある。

## 置き場所

| 場所 | 中身 |
|---|---|
| `cmd/server/` | API サーバーの入り口 |
| `cmd/measure/` | 本物の API で問いを生成して、引用が本文と合う割合と時間を測るコマンド |
| `internal/urlnorm/` | 同じ記事かを比べるために、URL を整える |
| `internal/article/` | 記事の取得（ページを取り、本文を Markdown 風の文字列にする）と、登録、読み出し |
| `internal/question/` | 問いの生成（Claude の API を呼んで、問いの候補を受け取る）、検証（引用を本文と照らす）、保存と、この3つをつなぐ流れ。保存した問い、要点、根拠の読み出し。プロンプトとスキーマも、ここにある |
| `internal/admin/` | 利用者が運営者かどうかを、GitHub の ID で見分ける |
| `internal/quota/` | LLM を呼んだ回数を数え、1人1日の上限と、全員で1か月の上限を守る |
| `internal/answer/` | 利用者が読みながら書いた答えの記録と、読み出し |
| `internal/login/` | GitHub に聞いて、ログインした人がどの利用者かを決める |
| `internal/session/` | ログインの状態を DB に持つ。作る、確かめる、無効にする |
| `internal/httpapi/` | HTTP の入り口（ハンドラ）。結果とエラーを、JSON の応答に直す |
| `migrations/` | goose のマイグレーション（SQL）。sqlc もここをスキーマとして読む |
| `internal/db/queries/` | sqlc に渡すクエリ（SQL） |
| `internal/db/` | sqlc が生成する Go のコード。手で直さない |
| `internal/testdb/` | DB を使うテストに、マイグレーションを当てた空のスキーマを渡す |

## 動かし方

コマンドは `backend/` で実行する。PostgreSQL はリポジトリの直下の `compose.yaml` で立てる。

```sh
# PostgreSQL を立てる（開発用の seidoku と、テスト用の seidoku_test ができる）
docker compose up -d --wait

# マイグレーションを当てる
go tool goose -dir migrations postgres "postgres://seidoku:seidoku@localhost:54320/seidoku?sslmode=disable" up

# マイグレーションを足す
go tool goose -dir migrations -s create <名前> sql

# クエリから Go のコードを生成する
go tool sqlc generate

# テスト（compose の PostgreSQL が要る）
go test ./...

# 使っている部品に、知られている弱点がないかを調べる（CI でも、PR のときと毎週月曜に流れる）
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# サーバーを起動する。先に、.env を作っておく（下の「GitHub でのログイン」）
set -a; . ../.env; set +a
WRITES_OPEN=true go run ./cmd/server
```

書き込む入り口（記事の登録と、答えの記録）は、`WRITES_OPEN=true` を付けたときだけ開く。付けないと 403 を返す。公開するサーバーで設定を忘れても、閉じたままになるようにするため。

記事を登録すると、本物の Claude の API を呼んで問いを作る。クレジットを使う。認証は、下の「問いの生成を測る」と同じ。キーもサインインもなくても、サーバーは起動する。

LLM を呼べるのは、1人1日3回までと、全員で1か月の上限まで。次の2つの環境変数で変えられる。どちらもなくてよい。数字として読めない値を入れると、サーバーは起動しない。

| 環境変数 | 値 | ないとき |
|---|---|---|
| `MONTHLY_LLM_CALL_LIMIT` | 全員で1か月に LLM を呼べる回数。`0` にすると、だれも新しく登録できない | 1400回 |
| `ADMIN_GITHUB_ID` | 運営者の GitHub の ID。この人だけは、1日3回の上限に入れず、どのサイトのページでも登録できる | 全員が1日3回までで、決まったサイトの記事だけ |

運営者のほかの人が登録できるのは、決まったサイトの記事のページだけ。今は Zenn の記事だけで、Qiita は、公式の API から取れるようにしてから足す。一覧は `internal/article/page.go` にある。

`ADMIN_GITHUB_ID` には、ユーザー名ではなく、変わらない番号を入れる。自分の番号は `gh api user --jq .id` で分かる。

接続先は `.env.example` にある。テストは `TEST_DATABASE_URL` があればそこに、なければ compose のテスト用 DB につなぐ。

## GitHub でのログイン

サーバーは、次の3つの環境変数がないと起動しない。

| 環境変数 | 値 |
|---|---|
| `GITHUB_CLIENT_ID` | GitHub に登録したときに出る ID |
| `GITHUB_CLIENT_SECRET` | GitHub に登録したときに作る Secret。パスワードと同じ扱いにする |
| `GITHUB_REDIRECT_URL` | GitHub から戻ってくる URL。手元では `http://localhost:3000/api/login/callback` |

手元で使うものは、次の手順で用意する。公開するサーバーの分は、別に登録する。

1. リポジトリの直下で、`cp .env.example .env` を流す。`.env` は git に入らない
2. GitHub の Settings → Developer settings → OAuth Apps で、新しいアプリを登録する
   - Homepage URL：`http://localhost:3000`
   - Authorization callback URL：`http://localhost:3000/api/login/callback`
3. 出てきた Client ID と、「Generate a new client secret」で作った Secret を、`.env` に書く

戻ってくる URL が 8080 ではなく 3000 なのは、ブラウザは Next.js とだけ話し、Next.js が `/api/...` を Go に流すため。ログインを試すときは、画面のサーバーも立てておく。

## 問いの生成を測る

`cmd/measure` は、本番と同じ道（記事の取得と、問いの生成）を通して、本物の API で測る。DB は使わない。

```sh
# 記事を取得して、API を何回呼ぶかを出すだけ。API は呼ばない
go run ./cmd/measure

# 本物の API を呼ぶ。クレジットを使う
go run ./cmd/measure -call-api

# 記事と回数を絞る
go run ./cmd/measure -ids 03 -runs 1 -call-api
```

- 測る記事は `experiments/question-trial/materials.json` から選ぶ。既定は技術記事の5本を2回ずつ
- 結果は `experiments/question-measure/results/<日時>/` に、生成1回につき1つの JSON と、全体の表（`summary.md`）で書き出す
- 取得した本文は `experiments/question-measure/.cache/` に置く。git には入れない
- API の認証は SDK に任せる。環境変数 `ANTHROPIC_API_KEY` があればそれを、なければ Anthropic の CLI のサインイン（`ant auth login`）を使う。キーをファイルには書かない
