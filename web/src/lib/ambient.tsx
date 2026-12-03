import { decode } from "blurhash";
import { useEffect, useRef, type RefObject } from "react";

export type Palette = [string, string, string];

const cache = new Map<string, Palette>();
const fallback: Palette = ["#2a3150", "#3a2440", "#1f3a3a"];

// paletteOf reads three representative colours out of a BlurHash (top-left, bottom-right, centre),
// nudged brighter and more saturated so they read as light rather than mud on a dark page.
export function paletteOf(hash?: string): Palette {
  if (!hash) return fallback;
  const hit = cache.get(hash);
  if (hit) return hit;
  let out = fallback;
  try {
    const px = decode(hash, 6, 6);
    const avg = (x0: number, y0: number, x1: number, y1: number) => {
      let r = 0, g = 0, b = 0, n = 0;
      for (let y = y0; y < y1; y++)
        for (let x = x0; x < x1; x++) {
          const i = (y * 6 + x) * 4;
          r += px[i]; g += px[i + 1]; b += px[i + 2]; n++;
        }
      return vivid(r / n, g / n, b / n);
    };
    out = [avg(0, 0, 3, 3), avg(3, 3, 6, 6), avg(2, 1, 4, 5)];
  } catch {
    /* invalid hash */
  }
  cache.set(hash, out);
  return out;
}

function vivid(r: number, g: number, b: number) {
  // RGB -> HSL, then lift saturation and clamp lightness into a glowing band.
  r /= 255; g /= 255; b /= 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b);
  let h = 0, s = 0;
  const l = (max + min) / 2;
  if (max !== min) {
    const d = max - min;
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
    h /= 6;
  }
  const S = Math.min(0.85, s * 1.25 + 0.08);
  const L = Math.min(0.62, Math.max(0.38, l));
  return `hsl(${Math.round(h * 360)} ${Math.round(S * 100)}% ${Math.round(L * 100)}%)`;
}

export function glowStyle(p: Palette): React.CSSProperties {
  return {
    // closest-side keeps every pool inside the box, so the glow never shows a hard edge.
    background: `radial-gradient(closest-side at 40% 38%, ${p[0]}, transparent),
      radial-gradient(closest-side at 60% 62%, ${p[1]}, transparent),
      radial-gradient(closest-side at 50% 50%, ${p[2]}, transparent)`,
  };
}

let owner: symbol | null = null;

function apply(p: Palette) {
  const s = document.documentElement.style;
  s.setProperty("--amb-1", p[0]);
  s.setProperty("--amb-2", p[1]);
  s.setProperty("--amb-3", p[2]);
}

// useAmbient tints the page backdrop while the calling page is mounted.
export function useAmbient(p: Palette | null) {
  const key = p?.join();
  useEffect(() => {
    if (!p) return;
    const me = Symbol();
    owner = me;
    apply(p);
    return () => {
      if (owner === me) apply(fallback);
    };
  }, [key]);
}

// useAmbientInView tints the backdrop with p whenever the element is the one mostly on screen.
export function useAmbientInView(ref: RefObject<HTMLElement | null>, p: Palette) {
  const key = p.join();
  const pal = useRef(p);
  pal.current = p;
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const io = new IntersectionObserver(
      (es) => es.forEach((e) => e.isIntersecting && apply(pal.current)),
      { rootMargin: "-40% 0px -40% 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [ref, key]);
}

export function AmbientBackdrop() {
  return <div className="ambient-backdrop" aria-hidden />;
}
