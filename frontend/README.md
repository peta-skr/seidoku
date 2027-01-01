# frontend

seidoku の画面（Next.js）。構成と道具を選んだ理由は [ADR 0004](../docs/adr/0004-frontend.md) にある。

## 置き場所

| 場所 | 中身 |
|---|---|
| `src/app/layout.tsx` | どのページにも共通する外側（サービス名、登録のページへのボタン、書体） |
| `src/app/theme-button.tsx`、`src/app/theme-script.tsx`、`src/lib/theme.ts` | 明るい画面と暗い画面を切り替えるボタン、選んだ色を画面を描く前に付けるスクリプト、選んだ色を置く場所の名前 |
| `src/app/page.tsx`、`src/app/article-list.tsx` | 登録した記事から、読む記事を選ぶトップページ（`/`）と、その一覧 |
| `src/lib/search-articles.ts` | 記事の一覧から、検索の言葉に当てはまる記事を選ぶ。画面の中だけで探し、API は呼ばない |
| `src/app/genre-picture.tsx` | 記事のカードに付ける、ジャンルの絵。ジャンルを増やしたときは、ここにも足す |
| `src/app/register/` | 記事を登録するページ（`/register`）と、その入力欄 |
| `src/app/flow-steps.tsx` | 記事を開いてから終えるまでの流れ。上の2つのページの下に出す |
| `src/app/wave.tsx`、`src/app/line-icon.tsx` | トップページの帯に敷く波の模様と、ボタンなどに付ける小さな絵 |
| `src/app/not-found.tsx` | 開いた URL のページがないときの画面 |
| `src/app/articles/[id]/` | 問いを見て、読みながら答えるページ（`/articles/{id}`）。答えを書き、要点を確かめて終えるまでをする |
| `src/app/articles/[id]/answer-view.tsx` | 答えるページの全体。答えの状態を持ち、API を呼び、下の部品を並べる |
| `src/app/articles/[id]/` の `article-header.tsx`、`question-card.tsx`、`action-bar.tsx`、`page-message.tsx` | 見た目だけの部品。状態は持たず、渡された値だけで表示が決まる |
| `src/lib/api.ts` | Go の API を呼ぶ関数 |
| `src/lib/draft.ts` | 書いている途中の答えを、ブラウザ（localStorage）に保存する関数。デモでは、読み終えたあとの答えも置く |
| `src/lib/demo.ts` | デモとして動かすかを、環境変数から決める |
| `src/app/globals.css` | 画面で使う色と書体の名前。明るい画面と暗い画面の色を、並べて書く |
| `next.config.ts` | `/api/...` を Go の API へ流す設定 |

## 動かし方

コマンドは `frontend/` で実行する。Node.js 24 以上が要る。API は [backend/README.md](../backend/README.md) のとおりに立てる。

```sh
# 道具を入れる
npm ci

# 開発用のサーバーを立てる。http://localhost:3000 で開く
npm run dev

# 画面から API に届くかを確かめる。ok と返る（API を先に立てておく）
curl http://localhost:3000/api/healthz

# 書き方の確認と、型の確認を含むビルド
npm run lint
npm run build

# 使っている部品に、知られている弱点がないかを調べる（CI でも、PR のときと毎週月曜に流れる）
npm audit --audit-level=high
```

パッケージを足すときと上げるときは、公開から7日たっていない版は入らない。入れたときに、パッケージの中のスクリプトも動かない。どちらも、乗っ取られたパッケージへの備えで、設定と理由は `.npmrc` にある。弱点の直しを急いで入れるときは、`npm install <名前>@<版> --min-release-age=0` とする。

API を `http://localhost:8080` 以外に立てたときは、環境変数 `API_ORIGIN` で場所を渡す。`npm run build` で作ったものを動かすときは、ビルドのときの値が使われる。

ほかの人に触ってもらうデモとして動かすときは、環境変数 `NEXT_PUBLIC_DEMO=true` を渡す。トップページから登録のボタンがなくなり、登録のページも開けなくなる。書いた答えは、API に送らず、ブラウザにだけ置く。`true` 以外の値と、設定がないときは、デモにならない。これも、`npm run build` で作ったものを動かすときは、ビルドのときの値が使われる。
