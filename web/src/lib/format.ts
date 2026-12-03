const units: [number, string][] = [
  [60, "s"],
  [60, "m"],
  [24, "h"],
  [7, "d"],
  [4.35, "w"],
];

export function ago(iso: string) {
  let v = (Date.now() - new Date(iso).getTime()) / 1000;
  if (v < 45) return "now";
  for (const [n, u] of units) {
    if (v < n) return `${Math.floor(v)}${u}`;
    v /= n;
  }
  return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export const compact = (n: number) =>
  new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 }).format(n);

export const plural = (n: number, one: string, many = one + "s") => `${compact(n)} ${n === 1 ? one : many}`;
