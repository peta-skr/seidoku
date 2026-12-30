import { PageMessage } from "./articles/[id]/page-message";

/** 開いた URL のページがないときの画面。Next.js の既定の画面は、ボタンで選んだ色に従わないので、自分で用意する。 */
export default function NotFound() {
  return <PageMessage>ページが見つかりませんでした。</PageMessage>;
}
