import type { ReactNode } from "react";

/** カードに付ける絵1枚と、それを使うジャンル。 */
type Art = {
  /** この絵を使うジャンルか、大きい分類の名前。backend/internal/question/schema.json の genre と同じ書き方にする */
  genres: string[];
  /** 絵の後ろの色 */
  background: string;
  drawing: ReactNode;
};

/** どのジャンルにも当てはまらないときの絵。しおりの付いた書類 */
const otherArt: Art = {
  genres: ["その他"],
  background: "bg-[light-dark(#e9e6da,#4c4a3f)]",
  drawing: (
    <>
      <path d="M27 14q0-8 8-8h38l21 21v69q0 8-8 8H35q-8 0-8-8Z" fill="#fff" />
      <path d="M73 6v13q0 8 8 8h13" fill="#96d9fd" />
      <path d="M40 6v31l9-7 9 7V6" fill="#ff8970" />
      <path d="M41 53h39M41 69h39M41 85h22" />
    </>
  ),
};

/**
 * ジャンルの絵の一覧。絵は大きい分類ごとに付け、Go とセキュリティだけは専用の絵にする。
 * ジャンルを増やしたときは、ここにも足す。足し忘れたジャンルには、「その他」の絵が付く。
 */
const arts: Art[] = [
  {
    // 飛んでいるロケット
    genres: ["Go"],
    background: "bg-[light-dark(#cbe5fb,#24506a)]",
    drawing: (
      <>
        <path
          d="M21 54h15m-21 9h18m-7 9h12M39 45q32-32 69-31-2 42-32 69z"
          fill="#fff"
        />
        <circle cx="83" cy="39" r="10" fill="#96d9fd" />
        <path
          d="M46 39l-21-1 19-18 24 2M84 76l-2 21 19-22-1-21"
          fill="#ff8970"
        />
        <path d="m41 61-17 27 35-13" fill="#ffce53" />
        <path d="m48 54-6 8 18 18 7-6" fill="#5fc9ae" />
      </>
    ),
  },
  {
    // コードの出ている窓
    genres: [
      "言語",
      "Python",
      "JavaScript",
      "TypeScript",
      "Ruby",
      "PHP",
      "Java",
      "Kotlin",
      "Swift",
      "Rust",
      "C・C++",
      "C#",
    ],
    background: "bg-[light-dark(#c8eee0,#1f5b4c)]",
    drawing: (
      <>
        <path d="M14 26h92v58H14Z" fill="#fff" />
        <path d="M14 26h92v15H14z" fill="#79d0c7" />
        <path d="M23 33h1m7 0h1M43 51 31 62l12 10m34-21 12 11-12 10M64 50l-9 23" />
      </>
    ),
  },
  {
    // 地球と、矢印のカーソル
    genres: [
      "Web",
      "React",
      "Next.js",
      "Vue.js",
      "HTML・CSS",
      "Node.js",
      "Rails",
      "Laravel",
      "Spring Boot",
    ],
    background: "bg-[light-dark(#eedafa,#573a72)]",
    drawing: (
      <>
        <circle cx="54" cy="50" r="39" fill="#96d9fd" />
        <path d="M54 11c-23 23-23 55 0 78 23-23 23-55 0-78Z" fill="#fff" />
        <path d="M17 38h74M17 62h74" />
        <path d="m67 55 41 16-17 8-7 18Z" fill="#ffce53" />
      </>
    ),
  },
  {
    // アイコンの並んだスマートフォン
    genres: ["スマホアプリ", "iOS", "Android", "Flutter"],
    background: "bg-[light-dark(#fddcc9,#73452f)]",
    drawing: (
      <>
        <rect x="33" y="6" width="54" height="98" rx="12" fill="#fff" />
        <path d="M55 17h10" />
        <rect x="42" y="28" width="15" height="15" rx="4" fill="#ff8970" />
        <rect x="63" y="28" width="15" height="15" rx="4" fill="#ffce53" />
        <rect x="42" y="50" width="15" height="15" rx="4" fill="#5fc9ae" />
        <rect x="63" y="50" width="15" height="15" rx="4" fill="#82b5ff" />
        <path d="M43 77h34m-24 15h14" />
      </>
    ),
  },
  {
    // データベースの円筒
    genres: [
      "データベース",
      "PostgreSQL",
      "MySQL",
      "SQLite",
      "Redis",
      "MongoDB",
      "DynamoDB",
    ],
    background: "bg-[light-dark(#dfd6fd,#46397a)]",
    drawing: (
      <>
        <path d="M23 26v55c0 21 74 21 74 0V26" fill="#82b5ff" />
        <ellipse cx="60" cy="26" rx="37" ry="14" fill="#fff" />
        <path d="M23 43c0 21 74 21 74 0M23 62c0 21 74 21 74 0" />
        <path d="M36 46h1m-1 20h1m-1 18h1" strokeWidth="6" />
      </>
    ),
  },
  {
    // 雲と稲妻
    genres: ["クラウド", "AWS", "Google Cloud", "Azure", "Cloudflare"],
    background: "bg-[light-dark(#fbe5bd,#6b4d24)]",
    drawing: (
      <>
        <path
          d="M37 74C-1 74 8 31 36 36c14-40 61-24 59 6 27 4 23 32-1 32Z"
          fill="#fff"
        />
        <path d="M65 45 40 77h17l-4 25 31-37H66l10-20Z" fill="#ffcf49" />
      </>
    ),
  },
  {
    // 重ねたサーバー
    genres: ["インフラ", "Docker", "Kubernetes", "Terraform", "Linux"],
    background: "bg-[light-dark(#cfe9f0,#245361)]",
    drawing: (
      <>
        <rect x="17" y="10" width="86" height="27" rx="7" fill="#fff" />
        <rect x="17" y="41" width="86" height="27" rx="7" fill="#79d0c7" />
        <rect x="17" y="72" width="86" height="27" rx="7" fill="#fff" />
        <path d="M69 23.5h21m-21 31h21m-21 31h21" />
        <g strokeWidth="3">
          <circle cx="32" cy="23.5" r="4.5" fill="#ffce53" />
          <circle cx="46" cy="23.5" r="4.5" fill="#ff8970" />
          <circle cx="32" cy="54.5" r="4.5" fill="#ffce53" />
          <circle cx="46" cy="54.5" r="4.5" fill="#fff" />
          <circle cx="32" cy="85.5" r="4.5" fill="#ffce53" />
          <circle cx="46" cy="85.5" r="4.5" fill="#ff8970" />
        </g>
      </>
    ),
  },
  {
    // ロボットの顔
    genres: ["AI", "LLM", "機械学習"],
    background: "bg-[light-dark(#fbd5dc,#6d3850)]",
    drawing: (
      <>
        <rect x="20" y="28" width="80" height="59" rx="17" fill="#fff" />
        <path d="M60 28V16M20 47H10v19h10m80-19h10v19h-10" fill="#ff836c" />
        <circle cx="60" cy="13" r="6" fill="#ff836c" />
        <path d="M40 50v7m40-7v7" strokeWidth="8" />
        <path d="M51 69q9 9 18 0" />
      </>
    ),
  },
  {
    // 錠前
    genres: ["セキュリティ"],
    background: "bg-[light-dark(#ccdafb,#304a80)]",
    drawing: (
      <>
        <path
          d="M35 51V36a25 25 0 0 1 50 0v15H72V36a12 12 0 0 0-24 0v15Z"
          fill="#fff"
        />
        <rect x="24" y="46" width="72" height="49" rx="9" fill="#ffcd55" />
        <path d="M60 65v12" strokeWidth="8" />
        <circle cx="60" cy="65" r="5" />
      </>
    ),
  },
  {
    // つながった部品
    genres: [
      "設計・基礎",
      "設計",
      "分散システム",
      "ネットワーク",
      "アルゴリズム",
      "テスト",
      "Git",
    ],
    background: "bg-[light-dark(#dfe1f2,#3d4263)]",
    drawing: (
      <>
        <path d="M60 36v36M25 72V54h70v18" />
        <rect x="39" y="8" width="42" height="30" rx="7" fill="#ffce53" />
        <rect x="8" y="70" width="32" height="28" rx="7" fill="#5fc9ae" />
        <rect x="80" y="70" width="32" height="28" rx="7" fill="#ff8970" />
        <circle cx="60" cy="84" r="14" fill="#fff" />
      </>
    ),
  },
  otherArt,
];

/**
 * 記事のカードに付ける、ジャンルの絵と名前。スマホではカードの左、広い画面ではカードの上に置く。
 * genre が null（ジャンルのない記事）のときは、「その他」の絵だけを出し、名前は出さない。
 */
export function GenrePicture({ genre }: { genre: string | null }) {
  const art =
    arts.find((a) => genre !== null && a.genres.includes(genre)) ?? otherArt;

  return (
    <div
      className={`relative grid min-h-[138px] w-[32%] shrink-0 place-items-center bg-[radial-gradient(light-dark(#1b1c2816,#ffffff14)_1px,transparent_1.2px)] bg-size-[13px_13px] sm:h-[150px] sm:min-h-0 sm:w-full ${art.background}`}
    >
      {/* 絵は飾りなので、読み上げない。線の色と太さは、どの絵も同じ */}
      <svg
        aria-hidden="true"
        viewBox="0 0 120 110"
        fill="none"
        stroke="#182f38"
        strokeWidth="4"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="w-[82%] max-w-[110px] rotate-4 transition duration-250 motion-safe:group-hover:scale-105 motion-safe:group-hover:-rotate-4 sm:h-[110px] sm:w-auto sm:max-w-none"
      >
        {art.drawing}
      </svg>
      {genre !== null && (
        <span className="absolute right-[9px] bottom-[5px] text-xs font-bold text-[light-dark(#33354a,#f1f1f8)] sm:right-3.5 sm:bottom-[9px] sm:text-[13px]">
          {genre}
        </span>
      )}
    </div>
  );
}
