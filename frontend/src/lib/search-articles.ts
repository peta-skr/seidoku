import type { ArticleListItem } from "./api";

/**
 * 記事の一覧から、query の言葉に当てはまる記事だけを、元の順のまま返す。
 *
 * 題、ジャンル、サイト名のどれかに入っていれば、当てはまる。空白で区切ると、全部の言葉に当てはまる記事だけになる。
 * query が空のときは、全部の記事を返す。
 */
export function searchArticles(
  articles: ArticleListItem[],
  query: string,
): ArticleListItem[] {
  // 前後に空白があると空の言葉ができるが、空の言葉はどの記事にも当てはまるので、そのままでよい
  const words = normalize(query).split(/\s+/);

  return articles.filter((article) => {
    const text = normalize(
      [
        article.title,
        article.genre ?? "",
        new URL(article.source_url).hostname,
      ].join("\n"),
    );
    return words.every((word) => text.includes(word));
  });
}

/** 大文字と小文字、全角と半角の違いをなくす。「Ｇｏ」と「go」が、同じ文字になる。 */
function normalize(text: string): string {
  return text.normalize("NFKC").toLowerCase();
}
