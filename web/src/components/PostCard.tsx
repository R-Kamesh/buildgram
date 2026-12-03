import { useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import { glowStyle, paletteOf, useAmbientInView } from "../lib/ambient";
import { useAuth } from "../lib/auth";
import { ago, compact } from "../lib/format";
import { useLike } from "../lib/posts";
import type { Post } from "../lib/types";
import { Avatar } from "./Avatar";
import { BlurImage, srcSetFor } from "./BlurImage";
import { Caption } from "./Caption";
import { CommentIcon, HeartIcon } from "./Icons";

export function PostCard({ post, eager = false }: { post: Post; eager?: boolean }) {
  const { user } = useAuth();
  const nav = useNavigate();
  const like = useLike();
  const [burst, setBurst] = useState(0);
  const [bounce, setBounce] = useState(0);
  const lastTap = useRef(0);
  const frame = useRef<HTMLDivElement>(null);
  const pal = paletteOf(post.media.blurhash);
  useAmbientInView(frame, pal);

  const ratio = post.media.width && post.media.height ? post.media.width / post.media.height : 1;
  const toggle = (on: boolean) => {
    if (!user) return nav("/login");
    setBounce((b) => b + 1);
    like.mutate({ post, like: on });
  };
  const onImageTap = () => {
    const now = Date.now();
    if (now - lastTap.current < 320) {
      setBurst((b) => b + 1);
      if (!post.likedByMe) toggle(true);
    }
    lastTap.current = now;
  };

  return (
    <article className="group/post relative isolate px-3 md:px-0">
      <header className="flex items-center gap-3 px-1 pb-3">
        <Link to={`/${post.author.username}`} className="flex min-w-0 items-center gap-3 rounded-lg">
          <Avatar user={post.author} size={36} />
          <span className="min-w-0">
            <span className="block truncate text-[14.5px] font-semibold leading-tight">{post.author.displayName}</span>
            <span className="block truncate text-[13px] leading-tight text-ink-3">@{post.author.username}</span>
          </span>
        </Link>
        <Link
          to={`/p/${post.id}`}
          className="ml-auto rounded-md text-[13px] text-ink-3 transition-colors duration-200 hover:text-ink"
          title={new Date(post.createdAt).toLocaleString()}
        >
          {ago(post.createdAt)}
        </Link>
      </header>

      <div ref={frame} className="relative">
        <div className="post-glow" style={glowStyle(pal)} aria-hidden />
        <div
          className="relative overflow-hidden rounded-[20px] shadow-[0_24px_60px_-28px_rgba(0,0,0,.9)] ring-1 ring-white/[.06] select-none"
          onClick={onImageTap}
          onDoubleClick={(e) => e.preventDefault()}
        >
          <BlurImage
            src={post.media.urls?.md ?? ""}
            srcSet={srcSetFor(post.media.urls)}
            sizes="(min-width: 768px) 600px, 100vw"
            blurhash={post.media.blurhash}
            alt={post.caption || `Post by ${post.author.displayName}`}
            eager={eager}
            ratio={Math.max(0.8, Math.min(ratio, 1.91))}
            className="w-full"
          />
          {burst > 0 && (
            <span key={burst} className="heart-pop pointer-events-none absolute inset-0 grid place-items-center text-white drop-shadow-[0_6px_18px_rgba(0,0,0,.45)]">
              <HeartIcon filled width={96} height={96} strokeWidth={1.2} />
            </span>
          )}
        </div>
      </div>

      <div className="px-1 pt-3">
        <div className="-ml-2 flex items-center">
          <button
            onClick={() => toggle(!post.likedByMe)}
            className={`flex h-10 items-center gap-1.5 rounded-full px-2 text-[14px] font-semibold tabular-nums transition-colors duration-200 hover:bg-white/[.06] ${post.likedByMe ? "text-rose" : "text-ink"}`}
            aria-pressed={post.likedByMe}
            aria-label={`${post.likedByMe ? "Unlike" : "Like"}, ${post.likeCount} likes`}
          >
            <span key={bounce} className={bounce ? "like-bounce" : ""}>
              <HeartIcon filled={post.likedByMe} />
            </span>
            {compact(post.likeCount)}
          </button>
          <Link
            to={`/p/${post.id}`}
            className="flex h-10 items-center gap-1.5 rounded-full px-2 text-[14px] font-semibold tabular-nums transition-colors duration-200 hover:bg-white/[.06]"
            aria-label={`${post.commentCount} comments`}
          >
            <CommentIcon /> {compact(post.commentCount)}
          </Link>
        </div>
        {post.caption && (
          <p className="mt-1 max-w-[65ch] text-[15px] leading-[1.55] break-words text-ink-2">
            <Link to={`/${post.author.username}`} className="mr-1.5 font-semibold text-ink">
              {post.author.username}
            </Link>
            <Caption text={post.caption} />
          </p>
        )}
        {post.commentCount > 0 && (
          <Link to={`/p/${post.id}`} className="mt-1.5 inline-block rounded text-[14px] text-ink-3 transition-colors duration-200 hover:text-ink-2">
            {post.commentCount === 1 ? "View 1 comment" : `View all ${post.commentCount} comments`}
          </Link>
        )}
      </div>
    </article>
  );
}

export function PostCardSkeleton() {
  return (
    <div className="px-3 md:px-0" aria-hidden>
      <div className="flex items-center gap-3 px-1 pb-3">
        <div className="skeleton h-9 w-9 rounded-full" />
        <div className="space-y-1.5">
          <div className="skeleton h-3 w-28 rounded" />
          <div className="skeleton h-3 w-20 rounded" />
        </div>
      </div>
      <div className="skeleton aspect-square w-full rounded-[20px]" />
      <div className="space-y-2 px-1 pt-4">
        <div className="skeleton h-3 w-24 rounded" />
        <div className="skeleton h-3 w-3/4 rounded" />
      </div>
    </div>
  );
}
