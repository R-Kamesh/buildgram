import { Link } from "react-router";
import { compact } from "../lib/format";
import type { Post } from "../lib/types";
import { BlurImage } from "./BlurImage";
import { CommentIcon, HeartIcon } from "./Icons";

export function PostGrid({ posts, feature = false }: { posts: Post[]; feature?: boolean }) {
  return (
    <div className="grid grid-cols-3 gap-0.5 md:gap-1.5">
      {posts.map((p, i) => {
        const big = feature && i % 10 === 0;
        return (
          <Link
            key={p.id}
            to={`/p/${p.id}`}
            className={`group relative block aspect-square overflow-hidden md:rounded-lg ${big ? "col-span-2 row-span-2" : ""}`}
            aria-label={p.caption || `Post by ${p.author.displayName}`}
          >
            <BlurImage src={big ? p.media.urls!.md : p.media.urls!.sm} blurhash={p.media.blurhash} alt="" eager={i < 12} className="h-full w-full" />
            <span className="absolute inset-0 hidden items-center justify-center gap-5 bg-ink/45 text-[15px] font-semibold text-white group-hover:flex group-focus-visible:flex">
              <span className="flex items-center gap-1.5">
                <HeartIcon filled width={20} height={20} /> {compact(p.likeCount)}
              </span>
              <span className="flex items-center gap-1.5">
                <CommentIcon width={20} height={20} /> {compact(p.commentCount)}
              </span>
            </span>
          </Link>
        );
      })}
    </div>
  );
}

export function GridSkeleton({ n = 9 }: { n?: number }) {
  return (
    <div className="grid grid-cols-3 gap-0.5 md:gap-1.5" aria-hidden>
      {Array.from({ length: n }, (_, i) => (
        <div key={i} className="skeleton aspect-square md:rounded-lg" />
      ))}
    </div>
  );
}
