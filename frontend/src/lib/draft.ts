// 書いている途中の答えを、ブラウザ（localStorage）に置く。読み込み直しても、続きから書けるようにするため。
// デモでは、サーバーに答えを送らないので、読み終えたあとの答えもここに置く

/** 記事1つ分の、ブラウザに置く答え。answers と gaveUp は、問いの ID をキーにする。 */
export type Draft = {
  answers: Record<string, string>;
  gaveUp: Record<string, boolean>;
  /** 「答えを見る」を押したか。読み込み直しても、答えを直せないままにするために持つ */
  revealed: boolean;
  /** デモで「終える」を押したか。デモでなければ、終えたときに消すので、true で保存されることはない */
  finished: boolean;
};

/** 記事 articleId の、ブラウザに置いた答えを読む。なければ null。 */
export function loadDraft(articleId: string): Draft | null {
  try {
    const saved = localStorage.getItem(draftKey(articleId));
    return saved === null ? null : JSON.parse(saved);
  } catch {
    // ブラウザの設定で使えないときや、中身が壊れているときは、何も書いていないものとして始める
    return null;
  }
}

/** 記事 articleId の答えを、ブラウザに保存する。前に保存したものは、置き換える。 */
export function saveDraft(articleId: string, draft: Draft): void {
  try {
    localStorage.setItem(draftKey(articleId), JSON.stringify(draft));
  } catch {
    // 保存できなくても、答えを書いて「終える」ことはできるので、止めない
  }
}

/** 記事 articleId の、ブラウザに置いた答えを消す。 */
export function removeDraft(articleId: string): void {
  try {
    localStorage.removeItem(draftKey(articleId));
  } catch {
    // 使えないブラウザでは、保存もされていないので、消すものがない
  }
}

function draftKey(articleId: string): string {
  return `seidoku:draft:${articleId}`;
}
