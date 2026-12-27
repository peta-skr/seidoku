import type { Metadata } from "next";
import { Murecho } from "next/font/google";
import Link from "next/link";
import "./globals.css";

// subsets は、先に読み込んでおく文字の範囲。日本語の文字は、画面に出たものだけが、あとから読み込まれる
const murecho = Murecho({
  variable: "--font-murecho",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: "seidoku",
  description: "技術記事を読んで問いに答え、間隔をあけて復習する",
};

/** どのページにも共通する外側。サービス名と、中身を置く幅を決める。 */
export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="ja" className={`${murecho.variable} scroll-pb-24`}>
      {/* 縦に並べて、画面の高さまで伸ばす。中身が短くても、答える画面の下の帯が、画面の下に付くようにするため */}
      <body className="flex min-h-dvh flex-col bg-white font-sans leading-[1.8] text-ink antialiased">
        <header className="mx-auto w-full max-w-[860px] px-6 pt-6">
          <Link
            href="/"
            className="bg-marker px-1.5 text-lg leading-[1.7] font-extrabold"
          >
            seidoku
          </Link>
        </header>
        {children}
      </body>
    </html>
  );
}
