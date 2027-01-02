# seidoku

[![backend](https://github.com/peta-skr/seidoku/actions/workflows/backend.yml/badge.svg)](https://github.com/peta-skr/seidoku/actions/workflows/backend.yml)
[![frontend](https://github.com/peta-skr/seidoku/actions/workflows/frontend.yml/badge.svg)](https://github.com/peta-skr/seidoku/actions/workflows/frontend.yml)

技術記事を読んでも、しばらくすると内容を思い出せない。この自分の困りごとを解くために作っている、個人開発の Web サービス。

記事の URL を登録すると、その記事の仕組みや理由を問う「問い」が LLM で作られる。同じ問いを、読む前（問いだけを見る）、読みながら（答えを探して書き込む）、翌日以降（本文を閉じて思い出す）の三段階で使い、翌日以降は間隔反復のアルゴリズム（FSRS）で出題日を決める。

> **状態（2026年12月28日時点）：開発中**
>
> 記事を登録し、問いを見て、読みながら答えを書き、要点を確かめて終えるところまでが、手元の PC の画面で動く。本物の Claude の API でも、登録から終えるまでを通して確かめた。次は、登録済みの記事を、ほかの人がブラウザで触れるデモを出す。翌日以降の復習は、そのあとに作る。

## 画面

トップページには、登録した記事が並ぶ。題、ジャンル、サイト名で探せて、新しい順と古い順を選べる。カードの絵は、LLM が記事ごとに選んだジャンルで決まる。画面の色は、明るい色と暗い色を切り替えられる。

![トップページ。検索欄と並び替えの下に、Go、PostgreSQL、分散システムの記事のカードが、ジャンルの絵と一緒に並んでいる](docs/images/list.png)

ここからは、Go の公式ブログの記事 [Go Concurrency Patterns: Context](https://go.dev/blog/context) を登録したときの画面。問いと要点は、Claude の API が作ったもの。

**1. 記事の URL を登録する。** 1分ほどで問いができる。

![記事を登録するページ。URL の入力欄と「登録する」のボタンがあり、下に登録したあとの流れが出ている](docs/images/register.png)

**2. 先に問いを読み、元の記事を読みながら答えを書く。** 要点は、まだ見えない。

![読みながら答えるページ。1問目に答えが書いてあり、下の帯に「答えた問い 1 / 4」と出ている](docs/images/answer.png)

**3. 全部書いたら、要点と照らして終える。** 要点には、根拠になった記事の文が付く。引用が本文にない問いは、保存する前に捨てている。

![要点を確かめるページ。左に書いた答え、右に要点と、蛍光ペンを引いた記事の文が並んでいる](docs/images/key-points.png)

## 使う流れと、今できているところ

| | 流れ | 状態 |
|---|---|---|
| 1 | 記事の URL を入れると、本文とタイトルが保存される | 実装済み。`POST /articles` に URL を送ると、ページを取得し、本文を Markdown 風の文字列にして、DB に登録する。同じ記事は、二度登録しない |
| 2 | 保存した記事から、問いと模範解答の要点を作る。本文に根拠がある問いだけを残す | 実装済み。記事を登録すると、LLM を呼んで問いの候補を受け取り、根拠の引用を本文と照らして検証し、通った問いを保存する。2問に届かなければ、作れなかった理由を記事に残す。候補を受け取るところは[本物の API で測り](experiments/question-measure/README.md)、今のプロンプトでは、根拠の引用138件が、すべて本文と一字一句合った。登録から保存までも、画面から本物の API で通して動かした |
| 3 | 読む前に問いだけを見て、読みながら答えを書き込む | 実装済み。画面から、答えを書き、要点を確かめて終えるところまでできる。書きかけの答えはブラウザに保存し、読み込み直しても続きから書ける。読み終えた記事を開き直すと、書いた答えと要点が出る。`GET /articles` が、問いがある記事の一覧を、新しく登録した順に返す。トップページに、この一覧が出る。`GET /articles/{id}` が記事と問いを返し、`GET /articles/{id}/key-points` が要点と根拠を返す。`POST /articles/{id}/answers` が、全部の問いの答えと、読み終えたことを記録し、`GET /articles/{id}/answers` が、書いた答えを返す |
| 4 | 翌日以降、「今日の復習」で同じ問いに答える。言えた要点の数から、次の出題日が決まる | これから。方式と設定は [ADR 0001](docs/adr/0001-scheduling.md) で決めた |

フェーズ1で作るものと作らないものは [docs/phase1-scope.md](docs/phase1-scope.md) にある。

## 設計で考えたこと

実装の前に、決めたことと、選ばなかった案とその理由を文書に残している。

### 作る前に、実際の資料で試した

技術記事、論文、公式ドキュメントの7本で問いを生成し、根拠の引用が本文に実在するかを機械的に照合した。

- 30問に付いた根拠の引用93件は、すべて本文と一字一句一致した
- 記事5本の20問を評価すると、そのまま使えるのは4問、根拠だけ直せば使えるのが8問、問い方や模範解答から直すのが8問だった（1問ごとの評価は Codex に任せ、自分は2本を読んで、問いが記事の内容に合っているかを確かめた）
- 図や表、数式が本文の抽出で落ちることが分かり、最初に作る対象を技術記事だけに絞った

誰がどの作業をしたか（自分、Claude Code、Codex）も記録している。→ [試行の記録](experiments/question-trial/README.md)、[評価](experiments/question-trial/evaluation.md)

### 復習の方式は、ライブラリを動かして決めた

SM-2 の自作ではなく、FSRS のライブラリ（go-fsrs）を使う。決める前に動かして、次のことを確かめた。

- go-fsrs は、前回の復習からの経過日数を UTC の日付の差で数える。日本時間の0時から9時に復習すると日数がずれ、思い出せたのに間隔が伸びなかった。ライブラリには、日本時間の日付をそのまま UTC の日付にして渡すと決めた
- 1問に数分かかる問いなので、単語カードと同じ設定では復習が回らない。180日分を試算し、復習の上限が1日5問なら、読めるのは週2〜3本という目安を出した

→ [ADR 0001：復習のスケジューリング方式](docs/adr/0001-scheduling.md)

### 守りたい決まりは、DB の制約で持たせる

- 根拠の引用と要点が、別々の問いのものどうしで結び付かないことを、アプリの確認ではなく複合 FK で縛る。アプリで確かめる形は、確かめ忘れると防げないため
- 全員で共有するもの（記事、問い）と、人ごとのもの（書いた答え、復習の状態）を最初から分ける。フェーズ1の利用者は自分1人だが、公開するときに利用者を増やすだけで済むようにした

→ [データモデル](docs/data-model.md)（ER 図と、選ばなかった持ち方の一覧がある）

### 同じ記事を二度登録しないように、URL を整える

`?utm_source=...` や `#見出し` が付いただけの URL を、同じ記事として扱う。

- 落とすクエリは、追跡用と分かっている名前だけにした。落とし損ねても問いを二度作るだけで済むが、意味のあるクエリ（`?p=123` など）を落とすと、別の記事を同じ記事として扱ってしまうため
- 整えた URL は、同じ記事かを比べるためだけに使う。本文の取得には、入力されたままの URL を使う。`www.` を外すなどで開けなくなるサイトがありうるため

→ [データモデル 1章「URL の整え方」](docs/data-model.md)、[`backend/internal/urlnorm`](backend/internal/urlnorm/urlnorm.go)

### 道具は、SQL とテストが見える形で選んだ

- DB は sqlc と pgx で扱う。SQL を自分で書き、DB の制約をそのまま書けるため
- ルーティングは標準の `net/http` を使う。フェーズ1の API の数なら足りるため
- DB を使うテストは、テストごとに別のスキーマを作ってマイグレーションを当てる。`go test ./...` はパッケージを並行に流すので、スキーマを共有するとデータがぶつかるため

→ [ADR 0002：リポジトリの構成とバックエンドの道具](docs/adr/0002-repository-and-backend-tools.md)

### LLM の呼び出しは、測ってから値を決めた

- 返事は、構造化出力（JSON Schema）で受け取る。スキーマで縛れない決まり（要点は2〜3個、など）は、受け取ったあとにアプリで確かめる
- 本物の API で、技術記事5本を2回ずつ流した。根拠の引用130件はすべて本文と合い、1回に16秒から53秒かかった。この数字から、出力の上限と、時間切れまでの秒数を決めた
- できた問いを読むと、文の途中で切れて主語が落ちた引用があった。プロンプトを直して同じ記事で測り直し、切れた引用がなくなり、本文と合う割合も落ちていないことを確かめてから採った
- 失敗は、やり直せば通るかどうかで分ける。API につながらないなどの一時的な失敗では、記事に理由を残さない。たまたま API が落ちていた日に登録した記事が、ずっと使えなくならないようにするため

→ [ADR 0003：問いの生成での LLM の呼び出し方](docs/adr/0003-question-generation-llm.md)、[本物の API で測った記録](experiments/question-measure/README.md)

### 画面からの長い要求が、途中で切れないようにした

- ブラウザは `/api/...` だけを呼び、Next.js が Go の API へ転送する。画面と API が同じ場所に見えるので、CORS の設定が要らない
- 問いの生成には1分近くかかるのに、転送の時間切れは既定で30秒だった。返事に35秒かかる偽の API で確かめてから、Go の側の時間切れより長い180秒に延ばした

→ [ADR 0004：画面と API のつなぎ方と、画面の道具](docs/adr/0004-frontend.md)

サービス全体の企画（記事の選別、通知、インフラの費用、著作権への配慮）は [企画メモ](portfolio-plan.md) にある。

<!-- ここに「AI の使い方」の節を書く（あとで自分で書く） -->

## 実装済みのコード

| 場所 | 中身 |
|---|---|
| [`backend/internal/urlnorm`](backend/internal/urlnorm/urlnorm.go) | 同じ記事かを比べるために URL を整える |
| [`backend/internal/article/fetch.go`](backend/internal/article/fetch.go) | ページを取得して、記事の題と本文を取り出す。時間（10秒）とサイズ（5MB）に上限を置き、失敗は理由の種類（404、時間切れ、HTML でない、など）で返す。サーバーの内側の宛先（ループバックやプライベートアドレス）には、つながない |
| [`backend/internal/article/markdown.go`](backend/internal/article/markdown.go) | 本文の HTML を、問いの生成に渡す Markdown 風の文字列にする。根拠の引用を本文と照合するので、本文にない文字（エスケープの `\` など）を足さない |
| [`backend/internal/article/register.go`](backend/internal/article/register.go) | 記事と入力された URL の2行を、1つのトランザクションで登録する |
| [`backend/internal/article/service.go`](backend/internal/article/service.go) | URL から記事を登録する流れ。登録済みかを探し、なければ取得して登録する。まだ問いを作っていない記事なら、問いも作る。同じ URL がほぼ同時に来ても、記事は1つになる。登録した記事の一覧と、1本ずつの読み出しも、ここにある |
| [`backend/internal/httpapi`](backend/internal/httpapi/article.go) | HTTP の入り口。失敗は、種類ごとに決めたステータス、`code`、利用者に見せる文で返す |
| [`backend/internal/question/claude.go`](backend/internal/question/claude.go) | Claude の API を呼んで、問いの候補を受け取る。[プロンプト](backend/internal/question/prompt.md)と[スキーマ](backend/internal/question/schema.json)はファイルに置き、ビルドのときに取り込む。失敗は、記事に理由を残すかどうかを決められるように、種類で返す |
| [`backend/internal/question/verify.go`](backend/internal/question/verify.go) | 問いの候補を検証する。形の決まりから外れた問い、URL かメールアドレスが入った問い、根拠の引用が本文に一字一句同じ形でない問いを捨て、残りを本文の順に並べる。2問に届かなければ、作れなかった理由を返す |
| [`backend/internal/question/save.go`](backend/internal/question/save.go) | 検証を通った問いを、1つのトランザクションで保存する。作れなかったときは、記事に理由を残す。同じ記事に二度書こうとしたときは、先に書いたほうを残す |
| [`backend/internal/question/make.go`](backend/internal/question/make.go) | 生成、検証、保存をつなぐ。長すぎる本文では LLM を呼ばない。やり直せば通るかもしれない失敗では、記事に何も残さない |
| [`backend/internal/question/reader.go`](backend/internal/question/reader.go) | 保存した問いを読む。読む前に見せる問いと、答えになる要点と根拠を、別々に返す |
| [`backend/internal/answer`](backend/internal/answer/finish.go) | 読みながら書いた答えを、1つのトランザクションで記録し、読み終えた記事を開き直したときに返す。記事の問いが全部そろっていなければ断る。二度目に届いたときは、先の記録を残す |
| [`backend/cmd/measure`](backend/cmd/measure/main.go) | 本番と同じコードで、本物の API を呼んで、引用が本文と合う割合と時間を測るコマンド |
| [`backend/migrations`](backend/migrations/00001_create_articles.sql)、[`backend/internal/db`](backend/internal/db/queries) | goose のマイグレーションと、sqlc に渡すクエリ |
| [`backend/internal/testdb`](backend/internal/testdb/testdb.go) | DB を使うテストに、マイグレーションを当てた専用のスキーマを渡す |
| [`backend/cmd/server`](backend/cmd/server/main.go) | API サーバーの入り口。今あるのは `GET /healthz`、`POST /articles`、`GET /articles`、`GET /articles/{id}`、`GET /articles/{id}/key-points`、`POST /articles/{id}/answers`、`GET /articles/{id}/answers` |
| [`frontend`](frontend/README.md) | 画面（Next.js）。今あるのは、登録した記事を選ぶトップページ、記事を登録するページ、読みながら答えるページと、API へ転送する設定。デモとして動かすと、記事を登録するページがなくなり、書いた答えは API に送らず、ブラウザにだけ置く |

`cmd/measure` を除いて、どのパッケージにもテストがある。`backend/` を変えるプルリクエストごとに、GitHub Actions で `go vet` と `go test -race` を PostgreSQL 16 につないで流している。`frontend/` を変えるプルリクエストでは、lint と、型の確認を含むビルドを流している。

## 技術スタック

| | 今使っているもの | これから足すもの |
|---|---|---|
| バックエンド | Go、標準の `net/http`、Claude の API（anthropic-sdk-go） | go-fsrs（FSRS-6） |
| データベース | PostgreSQL 16、pgx、sqlc、goose | |
| 本文の抽出 | go-readability、html-to-markdown | |
| フロントエンド | Next.js、TypeScript、Tailwind CSS | |
| 開発と CI | Docker Compose、GitHub Actions | |
| 公開 | | 画面は Vercel、API は AWS Lambda、データベースは Neon に置く。そのあと、GitHub OAuth でのログインを足す |

## 動かし方

Go と Docker が要る。画面も動かすなら、Node.js 24 以上も要る。Go の版は [`backend/go.mod`](backend/go.mod) にある。

```sh
# PostgreSQL を立てる（開発用の seidoku と、テスト用の seidoku_test ができる）
docker compose up -d --wait

cd backend

# マイグレーションを当てる
go tool goose -dir migrations postgres "postgres://seidoku:seidoku@localhost:54320/seidoku?sslmode=disable" up

# テスト
go test ./...

# 設定のファイルを作る。GitHub でのログインに使う GITHUB_CLIENT_ID と GITHUB_CLIENT_SECRET は、自分で埋める。
# もらい方は backend/README.md の「GitHub でのログイン」にある。空のままだと、サーバーは起動しない
cp ../.env.example ../.env

# サーバーを起動する。WRITES_OPEN=true を付けないと、記事の登録と答えの記録を受け付けない
set -a; . ../.env; set +a
WRITES_OPEN=true go run ./cmd/server

# 別の端末で確かめる。ok と返る
curl http://localhost:8080/healthz

# 記事を登録して、問いを作る。記事の ID と題が返る。
# 本物の Claude の API を呼ぶので、サーバーを起動する端末に ANTHROPIC_API_KEY が要る（なければ ant auth login のサインインを使う）。
# 数十秒かかり、記事1本で 0.07〜0.19 ドルほどの費用がかかる
curl -X POST http://localhost:8080/articles -H "Content-Type: application/json" -d '{"url": "https://go.dev/blog/context"}'

# 記事と問いを見る。<id> には、登録したときに返った記事の ID を入れる
curl http://localhost:8080/articles/<id>
```

画面から使うときは、サーバーを起動したまま、別の端末で、リポジトリの直下から次を流す。

```sh
cd frontend
npm ci

# http://localhost:3000 で開く
npm run dev
```

マイグレーションの足し方や sqlc のコードの生成は [backend/README.md](backend/README.md) に、画面の動かし方は [frontend/README.md](frontend/README.md) にある。

## リポジトリの構成

```
.
├── portfolio-plan.md   企画メモ（サービス全体の構想）
├── roadmap.md          作業の流れと、どこまで済んだか
├── docs/
│   ├── phase1-scope.md フェーズ1で作るもの、作らないもの
│   ├── data-model.md   フェーズ1のデータモデル
│   ├── deploy.md       触れるデモを公開する手順
│   ├── images/         README に載せる画面の画像
│   └── adr/            方式や道具を決めた記録
├── experiments/
│   ├── question-trial/ 実際の資料7本で問いの生成を試した記録
│   └── question-measure/ 本物の API で問いの生成を測った記録
├── backend/            API サーバー（Go）
├── frontend/           画面（Next.js）
└── compose.yaml        ローカルで動かす PostgreSQL
```

## これから

| フェーズ | 終わったときの状態 | |
|---|---|---|
| 0. 設計 | コンセプト、データモデル、最初に作る範囲が文書になっている | 済み |
| 1. 検証用プロトタイプ | URL を登録すると問いが作られ、読みながら埋めて、翌日以降に出題される流れがローカルで動き、自分で使い始めている | **実装中** |
| 2. MVP | 認証とデプロイを入れて公開の URL で使えるようにし、記事の収集、深さの判定、通知を足す | |
| 3. 公開 | 利用規約などを整え、他の人が使える状態で公開する | |

フェーズ1が一通り動いたら2週間使い、[決めておいた目安](docs/phase1-scope.md)（復習をした日数、繰り越した復習の数など）と比べて、機能を足すか先に直すかを決める。
