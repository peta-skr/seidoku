import type { NextConfig } from "next";

// Go の API の置き場所。手元では backend/cmd/server の既定の待ち受け先になる
const apiOrigin = process.env.API_ORIGIN ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  // ブラウザは /api/... だけを呼び、Next.js が Go の API へ流す。
  // ブラウザから見ると画面と API が同じ場所にあるので、CORS の設定が要らない
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiOrigin}/:path*` }];
  },
  experimental: {
    // 転送の時間切れ（ミリ秒）。既定の30秒だと、問いを作っている途中で切れる。
    // Go の側の時間切れ（取得10秒と生成100秒）より長くして、Go が返すエラーを画面に届ける
    proxyTimeout: 180_000,
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
