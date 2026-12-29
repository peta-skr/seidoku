# 公開の手順（触れるデモ）

- 作成日：2026年12月29日
- 状態：手順を書いた段階。まだ通していない。通したら、違っていた所を直して、この行を消す
- 関連：[Issue #58](https://github.com/peta-skr/seidoku/issues/58)、[ADR 0004](adr/0004-frontend.md)

登録済みの記事を、ほかの人がブラウザで触れるようにする手順。AWS、Neon、Vercel の設定は、それぞれの画面で手作業する。画面のボタンやメニューの名前は、変わっていることがある。

---

## できあがりの形

```
訪問者のブラウザ
  │  画面と /api/...
  ▼
Vercel（画面）
  │  /api/... を転送
  ▼
AWS Lambda（Go の API。シンガポール）
  │
  ▼
Neon（PostgreSQL。シンガポール）
  ▲
  │  記事の登録
家の PC（Go の API と画面）
```

- 公開した API は、書き込みを受け付けない。Claude の API キーも置かない
- 記事の登録は、家の PC で動かしたサーバーを、Neon につないで行う

## 始める前に

### 費用を確かめる

どれも、このデモの使い方なら無料の枠に収まる見込み。次の値は、2026年12月29日に、公式のページを検索して確かめた。作る前に、ページを開いて見直す。

| サービス | 無料の枠 | 確かめるページ |
|---|---|---|
| Lambda | 月100万リクエストと、40万 GB 秒。期限はない | [料金](https://aws.amazon.com/lambda/pricing/) |
| Neon（Free） | 1つのプロジェクトにつき、容量 1GB、月 100 CU 時間、転送量 月 5GB。カードの登録は要らない。使い切ると、課金はされず、次の月まで止まる | [料金](https://neon.com/pricing) |
| Vercel（Hobby） | 個人の、商用でない使い方だけ | [料金](https://vercel.com/pricing) |

### 費用の知らせを作る（AWS）

AWS は、無料の枠を超えると課金される。先に、AWS の「Budgets」で、費用が出たらメールが届く予算を作る。

新しく作った AWS のアカウントは、はじめは Free plan になる。Free plan は、6か月たつか、もらったクレジットを使い切ると閉じる。デモを長く出しておくなら、その前に Paid plan に切り替える（[Free Tier の FAQ](https://aws.amazon.com/free/free-tier-faqs/)）。

### 秘密の値の扱い

Neon の接続文字列には、パスワードが入っている。Git、Issue、PR、Claude との会話には書かない。もれたら、Neon の画面でパスワードを作り直し、Lambda の環境変数も直す。

---

## 1. DB を作る（Neon）

1. プロジェクトを作る
   - PostgreSQL の版：16（テストと同じ）
   - 場所：AWS の Singapore（`ap-southeast-1`）。あとから変えられないので、ここで確かめる
2. 接続文字列をコピーする。**Connection pooling は切る**（ホスト名に `-pooler` が付かないほう）
3. 家の PC で、接続文字列を環境変数に入れる。打った文字が画面にも履歴にも残らないように、`read -rs` で受け取る

   ```sh
   read -rs DATABASE_URL && export DATABASE_URL
   ```

4. 同じ端末で、マイグレーションを当てる

   ```sh
   cd backend
   go tool goose -dir migrations postgres "$DATABASE_URL" up
   ```

   `successfully migrated database` と出れば、できている

## 2. 記事を登録する（家の PC）

本物の Claude の API を呼ぶので、記事1本ごとに費用がかかる（[README](../README.md) の「動かし方」）。

1. 手順1と同じ端末で、書き込みを開けてサーバーを起動する

   ```sh
   WRITES_OPEN=true go run ./cmd/server
   ```

2. 別の端末で、画面を起動する

   ```sh
   cd frontend
   npm run dev
   ```

3. `http://localhost:3000` を開き、デモに出す記事を登録する
   - 一覧は、新しく登録した順に並ぶ。最初に見せたい記事を、最後に登録する
   - **「終える」は押さない。** 押すと、自分の答えが公開用の DB に残る
4. 終わったら、サーバーを止めて、端末を閉じる。ふだんの作業で、公開用の DB につないだままにしないため

## 3. API を置く（AWS Lambda）

### 3-1. 置くファイルを作る

`backend/` で、Lambda で動く形にビルドして、zip にする。ファイルの名前は `bootstrap` で、zip のいちばん上に置く決まり。

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bootstrap ./cmd/server
zip bootstrap.zip bootstrap
```

Windows では、WSL の中で行う。Windows でふつうに zip を作ると、実行してよいという印が付かず、動かない。WSL を使わないときは、`zip` の代わりに、AWS の道具で固める。

```sh
go install github.com/aws/aws-lambda-go/cmd/build-lambda-zip@latest
build-lambda-zip -o bootstrap.zip bootstrap
```

### 3-2. 関数を作る

**はじめに、画面の右上のリージョンを「シンガポール（`ap-southeast-1`）」に切り替える。** 忘れると、東京などの別の場所にできる。

1. Lambda の画面で、**Event Function** の作成を選び、「一から作成」を選ぶ。Web Function は選ばない（理由は「この手順で決めたこと」にある）

   | 項目 | 値 |
   |---|---|
   | 関数名 | `seidoku-api` |
   | ランタイム | `provided.al2023`（Amazon Linux 2023） |
   | アーキテクチャ | x86_64 |

2. 「コード」で、`bootstrap.zip` をアップロードする
3. 「ランタイム設定」のハンドラを `bootstrap` にする
4. 「レイヤー」で「ARN を指定」を選び、次を足す。Lambda の要求を、ふつうの HTTP に直して Go のサーバーに渡す、AWS の部品（[Lambda Web Adapter](https://github.com/aws/aws-lambda-web-adapter)）

   ```
   arn:aws:lambda:ap-southeast-1:753240598075:layer:LambdaAdapterLayerX86:30
   ```

   最後の `30` は版の番号。新しい版は、部品の README にある

### 3-3. 関数を設定する

「設定」で、次のとおりにする。

| 場所 | 項目 | 値 | 理由 |
|---|---|---|---|
| 一般設定 | メモリ | 256 MB | |
| 一般設定 | タイムアウト | 15秒 | 既定の3秒だと、休んでいた DB が起きるのを待てないことがある |
| 環境変数 | `DATABASE_URL` | 手順1の接続文字列 | |
| 環境変数 | `ADDR` | `127.0.0.1:8080` | 部品が、要求を渡してくる先 |
| 同時実行 | 予約された同時実行数 | 5 | たくさん呼ばれても、費用と DB への接続が増えすぎないようにする |

- **`WRITES_OPEN` は入れない。** 入れなければ、登録と答えの記録は閉じたままになる
- 新しい AWS のアカウントでは、同時に動く数の上限が全体で10のことがある。そのときは予約できないので、設定しなくてよい（上限が10なら、それが歯止めになる）

### 3-4. 外から呼べるようにする

1. 「設定」の「関数 URL」で、認証タイプを `NONE` にして作る。画面から作ると、外から呼ぶための許可も一緒に付く
2. できた URL を使って、家の PC から確かめる。URL の最後の `/` は付けない

   ```sh
   API=https://xxxx.lambda-url.ap-southeast-1.on.aws

   # ok と返る
   curl $API/healthz

   # 登録した記事が返る
   curl $API/articles

   # 403 が返る。ほかの値が返ったら、公開を止めて WRITES_OPEN を見直す
   curl -i -X POST $API/articles -H "Content-Type: application/json" -d '{"url": "https://example.com/"}'
   ```

3. CloudWatch Logs で、`/aws/lambda/seidoku-api` の保持期間を1か月にする。そのままだと、ログがずっと残る

## 4. 画面を置く（Vercel）

1. GitHub とつないで、`peta-skr/seidoku` を取り込む。このとき、次を設定する

   | 項目 | 値 |
   |---|---|
   | Root Directory | `frontend` |
   | 環境変数 `API_ORIGIN` | 手順3の関数 URL。**最後の `/` は付けない** |
   | 環境変数 `NEXT_PUBLIC_DEMO` | `true` |

2. Settings の Functions で、Function Region を Tokyo（`hnd1`）にする。記事のページは、開かれるたびに Vercel の側で組み立てる。既定はアメリカ（ワシントン D.C.）なので、日本から遠い
3. Settings で、Node.js の版が 24 になっているかを見る
4. もう一度公開し直す（Redeploy）。環境変数はビルドのときに埋め込まれるので、変えたときも、公開し直すまで効かない

これからは、master に入るたびに、自動で公開される。

## 5. 確かめる

スマホの回線など、家の PC とは別の所から開く。

- [ ] トップページに、記事の一覧が出る。「記事を登録する」ボタンは出ない
- [ ] 記事を開くと、問いだけが見える。自分の答えは出ない
- [ ] 答えを書いて「答えを見る」を押すと、要点が出る
- [ ] 「終える」を押すと、読み終えた画面になる。開き直しても、書いた答えが残っている
- [ ] 10分以上たってから開いても、エラーにならない。Neon は、5分使われないと止まり、次につながったときに起きる

全部に印が付くまで、URL を人に教えない。

---

## コードを変えたとき

- **画面**：master に入ると、自動で公開される
- **API**：3-1 のとおりに zip を作り直して、Lambda の「コード」からアップロードする
- **マイグレーションを足したとき**：API より先に、手順1の3と4をもう一度行う
- **画面と API の両方を変えたとき**：API を先に出す。画面は master に入るとすぐ出るので、マージする前に API を上げておく

## うまくいかないとき

Lambda の失敗は、CloudWatch Logs の `/aws/lambda/seidoku-api` に出る。

| 見えるもの | 見る所 |
|---|---|
| 関数 URL が 403 で、`Forbidden` とだけ返る | 関数 URL の許可。`lambda:InvokeFunctionUrl` と `lambda:InvokeFunction` の両方が要る |
| 403 で、`writes_closed` と返る | 書き込みを閉じているため。正しい動き |
| 関数 URL が 500番台を返す | Go のサーバーが起動できていないことが多い。ログに `DATABASE_URL is not set` や、DB につながらないエラーがないかを見る。`Runtime.InvalidEntrypoint` なら、zip の中身の名前と置き場所を見る |
| 画面に「サーバーにつながりませんでした」と出る | Vercel の `API_ORIGIN`。直したら、公開し直す |
| 登録のボタンが出ている | Vercel の `NEXT_PUBLIC_DEMO`。直したら、公開し直す |

## 公開を止めるとき

すぐに止めるときは、Lambda の「同時実行」で、予約された同時実行数を 0 にする。要求がすべて断られ（429）、画面には「サーバーにつながりませんでした」と出る。元の数に戻すと、また動く。

やめるときは、Lambda の関数、Neon のプロジェクト、Vercel のプロジェクトを消す。

---

## この手順で決めたこと

置き場所などの大きな決定と理由は、[Issue #58](https://github.com/peta-skr/seidoku/issues/58) にある。ここには、手順を書くときに決めたことを残す。

- **DB へは、間に何もはさまず、じかにつなぐ（`-pooler` を使わない）。** マイグレーションは、じかにつなぐように Neon が勧めている。API も同じ接続文字列にすると、取り違えが起きない。同時に動く数を絞るので、接続が足りなくなることもない見込み
- **Lambda は、Event Function で作る。** 2026年10月に、HTTP のサーバーをそのまま動かせる Web Function が出た。部品（Lambda Web Adapter）が要らなくなるが、12月29日に調べた時点では、使えるのは Node.js などに限られ、Go が見当たらない。シンガポールにもない（[発表](https://aws.amazon.com/about-aws/whats-new/2026/10/aws-lambda-web-functions/)）
- **接続文字列は、Lambda の環境変数に置く。** AWS の画面に入れる人は自分だけなので、これで足りる。Secrets Manager は、費用がかかる
- **アーキテクチャは x86_64 にする。** 画面の既定と同じで、選び間違いが起きにくい

## 手元で確かめたこと

2026年12月29日に、クラウドの作業環境で試した。本物の AWS、Neon、Vercel では、まだ試していない。

- Lambda Web Adapter（1.0.0-rc1 を、配布元のコードからビルドしたもの。レイヤーの版とは違う）と、3-1 のとおりにビルドした Go のサーバーをつなぎ、Lambda の代わりの相手から、関数 URL と同じ形の要求を送った。`/healthz` と記事は 200、ない記事は 404、登録と答えの記録は 403 と `writes_closed` が返った
- Neon と同じ形の接続文字列（`sslmode=require` と `channel_binding=require` が付いたもの）で、手元の PostgreSQL 16 に、マイグレーションと API の両方がつながった
- DB の側から接続を切っても、次の要求でつなぎ直して 200 を返した
