import { Link } from "react-router";
import { compact } from "../lib/format";
import type { Post } from "../lib/types";
import { BlurImage } from "./BlurImage";
import { CommentIcon, HeartIcon } from "./Icons";

// Bento rhythm for Explore: every nine tiles get one large, one tall and one wide cell; dense flow fills the gaps.
// Tall and wide cells take their height from their neighbours on desktop, so their edges line up exactly.
const span = (i: number) => {
  switch (i % 9) {
    case 0:
      return "col-span-2 row-span-2 aspect-square";
    case 4:
      return "aspect-square md:row-span-2 md:aspect-auto md:h-full md:min-h-40";
    case 6:
      return "col-span-2 aspect-[2/1] md:aspect-auto md:h-full md:min-h-40";
    default:
      return "aspect-square";
  }
};

export function PostGrid({ posts, feature = false }: { posts: Post[]; feature?: boolean }) {
  return (
    <div className={`grid gap-1 md:gap-2 ${feature ? "grid-flow-dense grid-cols-2 md:grid-cols-4" : "grid-cols-3"}`}>
      {posts.map((p, i) => {
        const cls = feature ? span(i) : "aspect-square";
        const big = cls.includes("span-2");
        return (
          <Link
            key={p.id}
            to={`/p/${p.id}`}
            className={`group relative block overflow-hidden rounded-md md:rounded-2xl ${feature ? cls : "aspect-square"}`}
            aria-label={p.caption || `Post by ${p.author.displayName}`}
          >
            <BlurImage
              src={big ? p.media.urls!.md : p.media.urls!.sm}
              blurhash={p.media.blurhash}
              alt=""
              eager={i < 12}
              className="h-full w-full transition-transform duration-[250ms] ease-out group-hover:scale-[1.03] motion-reduce:transition-none motion-reduce:group-hover:scale-100"
            />
            <span className="absolute inset-0 hidden items-end gap-4 bg-gradient-to-t from-black/70 to-transparent p-3 text-[14px] font-semibold text-white group-hover:flex group-focus-visible:flex">
              <span className="flex items-center gap-1.5">
                <HeartIcon filled width={18} height={18} /> {compact(p.likeCount)}
              </span>
              <span className="flex items-center gap-1.5">
                <CommentIcon width={18} height={18} /> {compact(p.commentCount)}
              </span>
              {big && <span className="ml-auto truncate font-medium text-white/80">@{p.author.username}</span>}
            </span>
          </Link>
        );
      })}
    </div>
  );
}

export function GridSkeleton({ n = 9, feature = false }: { n?: number; feature?: boolean }) {
  return (
    <div className={`grid gap-1 md:gap-2 ${feature ? "grid-flow-dense grid-cols-2 md:grid-cols-4" : "grid-cols-3"}`} aria-hidden>
      {Array.from({ length: n }, (_, i) => (
        <div key={i} className={`skeleton aspect-square rounded-md md:rounded-2xl ${feature && i === 0 ? "col-span-2 row-span-2" : ""}`} />
      ))}
    </div>
  );
}
