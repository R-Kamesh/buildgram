import { decode } from "blurhash";
import { useEffect, useRef, useState } from "react";

// BlurImage paints the blurhash immediately, then lets the real image "develop" over it.
export function BlurImage({
  src,
  blurhash,
  alt,
  className = "",
  sizes,
  srcSet,
  eager = false,
  ratio,
}: {
  src: string;
  blurhash?: string;
  alt: string;
  className?: string;
  sizes?: string;
  srcSet?: string;
  eager?: boolean;
  ratio?: number; // width / height; sets the box size before the image loads
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const img = useRef<HTMLImageElement>(null);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    if (!blurhash || !canvas.current) return;
    try {
      const px = decode(blurhash, 32, 32);
      const ctx = canvas.current.getContext("2d")!;
      const data = ctx.createImageData(32, 32);
      data.data.set(px);
      ctx.putImageData(data, 0, 0);
    } catch {
      /* invalid hash: leave the neutral background */
    }
  }, [blurhash]);

  useEffect(() => {
    if (img.current?.complete && img.current.naturalWidth > 0) setLoaded(true);
  }, [src]);

  return (
    <div className={`relative overflow-hidden bg-line-2 ${className}`} style={ratio ? { aspectRatio: String(ratio) } : undefined}>
      {blurhash && <canvas ref={canvas} width={32} height={32} className="absolute inset-0 h-full w-full" aria-hidden />}
      <img
        ref={img}
        src={src}
        srcSet={srcSet}
        sizes={sizes}
        alt={alt}
        loading={eager ? "eager" : "lazy"}
        decoding="async"
        onLoad={() => setLoaded(true)}
        className={`develop absolute inset-0 h-full w-full object-cover ${loaded ? "is-developed" : ""}`}
      />
    </div>
  );
}

export const srcSetFor = (urls?: { sm: string; md: string; lg: string }) =>
  urls ? `${urls.sm} 320w, ${urls.md} 640w, ${urls.lg} 1080w` : undefined;
