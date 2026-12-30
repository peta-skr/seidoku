import type { Metadata, Viewport } from "next";
import { Noto_Sans_JP } from "next/font/google";
import Link from "next/link";
import { isDemo } from "@/lib/demo";
import { LineIcon } from "./line-icon";
import { ThemeButton } from "./theme-button";
import { ThemeScript } from "./theme-script";
import "./globals.css";

// subsets は、先に読み込んでおく文字の範囲。日本語の文字は、画面に出たものだけが、あとから読み込まれる
const notoSansJP = Noto_Sans_JP({
  variable: "--font-noto-sans-jp",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: "seidoku",
  description: "技術記事を読んで問いに答え、間隔をあけて復習する",
  // iPhone の Safari に、問いや要点の中の文字を、自動でリンクにしないよう頼む。
  // 記事に仕込まれた連絡先が問いに紛れても、押して外へ出られないようにするため。
  // 公開されている WebKit のソースが読むのは telephone だけで、email と url は、効くとは限らない
  formatDetection: { email: false, url: false, telephone: false },
};

export const viewport: Viewport = { colorScheme: "light dark" };

/** どのページにも共通する外側。サービス名、明暗の切り替え、記事を登録するページへのボタンを出す。 */
export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    // suppressHydrationWarning は、ThemeScript が付けた data-theme を、React に食い違いとして扱わせないため
    <html
      lang="ja"
      className={`${notoSansJP.variable} scroll-pb-24`}
      suppressHydrationWarning
    >
      {/* 縦に並べて、画面の高さまで伸ばす。中身が短くても、答える画面の下の帯が、画面の下に付くようにするため */}
      <body className="flex min-h-dvh flex-col bg-page font-sans leading-[1.8] text-ink antialiased">
        <ThemeScript />
        <header className="border-b border-line">
          <div className="mx-auto flex h-[66px] w-full max-w-[1148px] items-center gap-1 px-4 sm:h-[76px] sm:gap-3 sm:px-6">
            <Link
              href="/"
              className="mr-auto flex items-center gap-2 font-[Arial,sans-serif] text-[22px] leading-none font-bold tracking-[-0.045em] sm:text-[26px]"
            >
              <LineIcon
                name="book"
                className="size-[26px] -skew-x-10 text-accent sm:size-[31px]"
              />
              seidoku
            </Link>
            <ThemeButton />
            {!isDemo && (
              <Link
                href="/register"
                className="flex h-11 items-center gap-1.5 rounded-lg bg-accent px-3.5 text-sm font-bold text-on-accent hover:brightness-108 sm:gap-2.5 sm:px-[22px] sm:text-[15px]"
              >
                <LineIcon name="add" />
                記事を登録
              </Link>
            )}
          </div>
        </header>
        {children}
      </body>
    </html>
  );
}
