// 書いている途中の答えを、ブラウザ（localStorage）に置く。読み込み直しても、続きから書けるようにするため。
// ログインしていなければ、サーバーに答えを送らないので、読み終えたあとの答えもここに置く。
//
// 同じブラウザを何人かで使うと、ほかの人の書きかけが見えてしまうので、利用者ごとに分けて置く。
// どの関数も、userId には、ログインしている利用者の ID を渡す。ログインしていなければ null を渡す。

/** 記事1つ分の、ブラウザに置く答え。answers と gaveUp は、問いの ID をキーにする。 */
export type Draft = {
  answers: Record<string, string>;
  gaveUp: Record<string, boolean>;
  /** 「答えを見る」を押したか。読み込み直しても、答えを直せないままにするために持つ */
  revealed: boolean;
  /** ログインしないで「終える」を押したか。ログインしていれば、終えたときに消すので、true で保存されることはない */
  finished: boolean;
};

/** 記事 articleId の、ブラウザに置いた答えを読む。なければ null。 */
export function loadDraft(
  userId: string | null,
  articleId: string,
): Draft | null {
  try {
    const saved = localStorage.getItem(draftKey(userId, articleId));
    return saved === null ? null : JSON.parse(saved);
  } catch {
    // ブラウザの設定で使えないときや、中身が壊れているときは、何も書いていないものとして始める
    return null;
  }
}

/** 記事 articleId の答えを、ブラウザに保存する。前に保存したものは、置き換える。 */
export function saveDraft(
  userId: string | null,
  articleId: string,
  draft: Draft,
): void {
  try {
    localStorage.setItem(draftKey(userId, articleId), JSON.stringify(draft));
  } catch {
    // 保存できなくても、答えを書いて「終える」ことはできるので、止めない
  }
}

/** 記事 articleId の、ブラウザに置いた答えを消す。 */
export function removeDraft(userId: string | null, articleId: string): void {
  try {
    localStorage.removeItem(draftKey(userId, articleId));
  } catch {
    // 使えないブラウザでは、保存もされていないので、消すものがない
  }
}

/**
 * ログインしないで書いた答えを、ログインした利用者 userId のものにする。その人の書きかけがもうあれば、何もしない。
 * 写すのではなく移す。元を残すと、次にログインしたほかの人にも、同じ答えが見えてしまうため。
 */
export function takeOverGuestDraft(userId: string, articleId: string): void {
  try {
    const guest = localStorage.getItem(draftKey(null, articleId));
    const key = draftKey(userId, articleId);
    if (guest === null || localStorage.getItem(key) !== null) return;

    // 先に消すと、保存できなかったときに、書いた答えを失う
    localStorage.setItem(key, guest);
    localStorage.removeItem(draftKey(null, articleId));
  } catch {
    // 移せなくても、ログインしないで書いた答えは、元の場所に残っている
  }
}

function draftKey(userId: string | null, articleId: string): string {
  return userId === null
    ? `seidoku:draft:${articleId}`
    : `seidoku:draft:${userId}:${articleId}`;
}
