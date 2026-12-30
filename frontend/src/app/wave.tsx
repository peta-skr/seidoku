/** 少しずつずらした線。トップページの帯に敷く、波の模様になる。 */
const curves = Array.from({ length: 38 }, (_, i) => {
  const y = i * 4;
  return `M-12 ${138 + y}C124 ${152 - y} 182 ${-109 + y * 2} 280 ${(114 + y * 0.36).toFixed(1)}S418 ${(26 - y * 0.47).toFixed(1)} 566 ${22 + y}`;
}).join("");

/** トップページの帯の、右側に敷く波の模様。飾りなので、読み上げない。 */
export function Wave() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 520 220"
      className="absolute top-0 -right-[4%] -z-10 h-full mask-[linear-gradient(to_right,transparent_4%,#000_55%)] sm:-top-[22%] sm:-right-[2%] sm:h-[150%] dark:opacity-80"
    >
      <defs>
        <linearGradient id="wave-color">
          <stop stopColor="#9d8cff" stopOpacity="0" />
          <stop offset=".52" stopColor="#9581ff" />
          <stop offset="1" stopColor="#6ce9f5" />
        </linearGradient>
      </defs>
      <path d={curves} fill="none" stroke="url(#wave-color)" />
    </svg>
  );
}
