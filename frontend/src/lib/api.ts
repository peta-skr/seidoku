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
