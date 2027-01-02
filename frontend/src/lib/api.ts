// Go の API を呼ぶ関数を置く。/api/... は、next.config.ts の設定で Go の API へ流れる

/** API の呼び出しが失敗したときのエラー。message は、利用者にそのまま見せる文。 */
export class ApiError extends Error {
  constructor(
    /** 失敗の種類。Go の側の code と同じ値。API に届かなかったときは unreachable */
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

/** ログインしていないと使えない操作を、ログインしないでしたときの ApiError の code。途中でログインが切れたときも、これになる */
export const notLoggedInCode = "not_logged_in";

/** ログインしている利用者の ID を取る。ログインしていなければ null を返す。 */
export async function getMe(): Promise<string | null> {
  let res: Response;
  try {
    res = await fetch("/api/me");
  } catch {
    throw newUnreachableError();
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const body = await res.json().catch(() => null);

  if (res.ok && body) {
    return body.user_id;
  }
  if (body?.error) {
    throw new ApiError(body.error.code, body.error.message);
  }
  throw newUnreachableError();
}

/** この端末だけ、ログアウトする。もうログインが切れていても、成功する。 */
export async function logout(): Promise<void> {
  let res: Response;
  try {
    res = await fetch("/api/logout", { method: "POST" });
  } catch {
    throw newUnreachableError();
  }

  // 成功したときの返事（204）には、本文がない
  if (res.ok) {
    return;
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const body = await res.json().catch(() => null);

  if (body?.error) {
    throw new ApiError(body.error.code, body.error.message);
  }
  throw newUnreachableError();
}

/** POST /articles が返す記事のうち、画面で使う分。 */
export type RegisteredArticle = {
  id: string;
  /** 問いを作れなかった理由。作れたときは null */
  questions_failure_reason: string | null;
};

/**
 * url の記事を登録して、問いを作る。問いを作り終えるまで返らないので、1分ほどかかることがある。
 * もう登録してある記事なら、すぐに返る。
 */
export async function registerArticle(url: string): Promise<RegisteredArticle> {
  let res: Response;
  try {
    res = await fetch("/api/articles", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url }),
    });
  } catch {
    throw newUnreachableError();
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const body = await res.json().catch(() => null);

  if (res.ok && body) {
    return body;
  }
  if (body?.error) {
    throw new ApiError(body.error.code, body.error.message);
  }
  throw newUnreachableError();
}

function newUnreachableError(): ApiError {
  return new ApiError(
    "unreachable",
    "サーバーにつながりませんでした。時間をおいて、もう一度試してください。",
  );
}

/** GET /articles が返す記事1本。 */
export type ArticleListItem = {
  id: string;
  title: string;
  source_url: string;
  /** 問いの数。問いがない記事は一覧に入らないので、1以上になる */
  question_count: number;
  /** 記事のジャンル。カードの絵を選ぶのに使う。ジャンルを付ける前に登録した記事などでは null */
  genre: string | null;
};

/** 問いがある記事の一覧を取る。新しく登録した順に並んでいる。1本もなければ、空の配列を返す。 */
export async function listArticles(): Promise<ArticleListItem[]> {
  let res: Response;
  try {
    res = await fetch("/api/articles");
  } catch {
    throw newUnreachableError();
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const body = await res.json().catch(() => null);

  if (res.ok && body) {
    return body.articles;
  }
  if (body?.error) {
    throw new ApiError(body.error.code, body.error.message);
  }
  throw newUnreachableError();
}

/** GET /articles/{id} が返す記事のうち、画面で使う分。questions は、読む順に並んでいる。 */
export type Article = {
  title: string;
  source_url: string;
  questions: { id: string; body: string }[];
};

/** id の記事と、その問いを取る。記事がないときは、code が article_not_found の ApiError を投げる。 */
export async function getArticle(id: string): Promise<Article> {
  let res: Response;
  try {
    res = await fetch(`/api/articles/${id}`);
  } catch {
    throw newUnreachableError();
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const article = await res.json().catch(() => null);

  if (res.ok && article) {
    return article;
  }
  if (article?.error) {
    throw new ApiError(article.error.code, article.error.message);
  }
  throw newUnreachableError();
}

/** 要点1つと、その根拠になった記事の文。 */
export type KeyPoint = {
  body: string;
  /** heading は、文がある所の見出し。見出しがなければ空文字 */
  evidence: { quote: string; heading: string }[];
};

/** 問い1つ分の要点。問いの文はないので、Article の questions と id で突き合わせる。 */
export type QuestionKeyPoints = {
  id: string;
  key_points: KeyPoint[];
};

/** GET /articles/{id}/key-points が返す、記事の全部の問いの要点。 */
export type ArticleKeyPoints = {
  questions: QuestionKeyPoints[];
};

/** id の記事の、全部の問いの要点と根拠を取る。記事がないときは、code が article_not_found の ApiError を投げる。 */
export async function getKeyPoints(id: string): Promise<ArticleKeyPoints> {
  let res: Response;
  try {
    res = await fetch(`/api/articles/${id}/key-points`);
  } catch {
    throw newUnreachableError();
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const keyPoints = await res.json().catch(() => null);

  if (res.ok && keyPoints) {
    return keyPoints;
  }
  if (keyPoints?.error) {
    throw new ApiError(keyPoints.error.code, keyPoints.error.message);
  }
  throw newUnreachableError();
}

/** 問い1つに書いた答え。 */
export type Answer = {
  question_id: string;
  /** 書いた答え。「要点を見て終える」を押した問いでは、空文字や、途中まで書いた文でもよい */
  answer: string;
  /** 「要点を見て終える」を押した問いか */
  gave_up: boolean;
};

/**
 * id の記事を読み終えたことと、書いた答えを記録する。answers には、記事の全部の問いの分を入れる。
 * もう読み終えた記事では、何も変えずに成功する。
 */
export async function finishArticle(
  id: string,
  answers: Answer[],
): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`/api/articles/${id}/answers`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ answers }),
    });
  } catch {
    throw newUnreachableError();
  }

  // 成功したときの返事（204）には、本文がない
  if (res.ok) {
    return;
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const body = await res.json().catch(() => null);

  if (body?.error) {
    throw new ApiError(body.error.code, body.error.message);
  }
  throw newUnreachableError();
}

/** GET /articles/{id}/answers が返す、読み終えたときの記録。 */
export type AnswerRecord = {
  /** 読み終えた日時。まだ読み終えていなければ null */
  finished_at: string | null;
  /** 書いた答え。まだ読み終えていなければ、空の一覧 */
  answers: Answer[];
};

/** id の記事を読み終えたときの記録を取る。記事がないときは、code が article_not_found の ApiError を投げる。 */
export async function getAnswers(id: string): Promise<AnswerRecord> {
  let res: Response;
  try {
    res = await fetch(`/api/articles/${id}/answers`);
  } catch {
    throw newUnreachableError();
  }

  // Go の API が止まっていると、Next.js が JSON ではない 500 を返す。読めない返事は null にして、下で分ける
  const record = await res.json().catch(() => null);

  if (res.ok && record) {
    return record;
  }
  if (record?.error) {
    throw new ApiError(record.error.code, record.error.message);
  }
  throw newUnreachableError();
}
