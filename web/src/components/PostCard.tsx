import { useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import { useAuth } from "../lib/auth";
import { ago, plural } from "../lib/format";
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
    <article className="border-b border-line bg-panel md:rounded-2xl md:border">
      <header className="flex items-center gap-3 px-4 py-3">
        <Link to={`/${post.author.username}`} className="flex min-w-0 items-center gap-3">
          <Avatar user={post.author} size={34} />
          <span className="min-w-0">
            <span className="block truncate text-[14px] font-semibold leading-tight">{post.author.displayName}</span>
            <span className="block truncate text-[13px] leading-tight text-ink-3">@{post.author.username}</span>
          </span>
        </Link>
        <Link to={`/p/${post.id}`} className="ml-auto text-[13px] text-ink-3 hover:text-ink" title={new Date(post.createdAt).toLocaleString()}>
          {ago(post.createdAt)}
        </Link>
      </header>

      <div className="relative select-none" onClick={onImageTap} onDoubleClick={(e) => e.preventDefault()}>
        <BlurImage
          src={post.media.urls?.md ?? ""}
          srcSet={srcSetFor(post.media.urls)}
          sizes="(min-width: 768px) 560px, 100vw"
          blurhash={post.media.blurhash}
          alt={post.caption || `Post by ${post.author.displayName}`}
          eager={eager}
          ratio={Math.max(0.8, Math.min(ratio, 1.91))}
          className="w-full"
        />
        {burst > 0 && (
          <span key={burst} className="heart-pop pointer-events-none absolute inset-0 grid place-items-center text-white drop-shadow-[0_6px_18px_rgba(0,0,0,.35)]">
            <HeartIcon filled width={96} height={96} strokeWidth={1.2} />
          </span>
        )}
      </div>

      <div className="px-4 pt-2.5 pb-4">
        <div className="-ml-2 flex items-center gap-1">
          <button
            onClick={() => toggle(!post.likedByMe)}
            className={`grid h-10 w-10 place-items-center rounded-full transition-colors hover:bg-line-2 ${post.likedByMe ? "text-rose" : "text-ink"}`}
            aria-pressed={post.likedByMe}
            aria-label={post.likedByMe ? "Unlike" : "Like"}
          >
            <span key={bounce} className={bounce ? "like-bounce" : ""}>
              <HeartIcon filled={post.likedByMe} />
            </span>
          </button>
          <Link to={`/p/${post.id}`} className="grid h-10 w-10 place-items-center rounded-full hover:bg-line-2" aria-label="Comments">
            <CommentIcon />
          </Link>
        </div>
        <p className="mt-0.5 text-[14px] font-semibold">{plural(post.likeCount, "like")}</p>
        {post.caption && (
          <p className="mt-1 text-[14.5px] leading-snug break-words">
            <Link to={`/${post.author.username}`} className="mr-1.5 font-semibold">
              {post.author.username}
            </Link>
            <Caption text={post.caption} />
          </p>
        )}
        {post.commentCount > 0 && (
          <Link to={`/p/${post.id}`} className="mt-1.5 block text-[14px] text-ink-3 hover:text-ink-2">
            {post.commentCount === 1 ? "View 1 comment" : `View all ${post.commentCount} comments`}
          </Link>
        )}
      </div>
    </article>
  );
}

export function PostCardSkeleton() {
  return (
    <div className="border-b border-line bg-panel md:rounded-2xl md:border" aria-hidden>
      <div className="flex items-center gap-3 px-4 py-3">
        <div className="skeleton h-[34px] w-[34px] rounded-full" />
        <div className="space-y-1.5">
          <div className="skeleton h-3 w-28 rounded" />
          <div className="skeleton h-3 w-20 rounded" />
        </div>
      </div>
      <div className="skeleton aspect-square w-full" />
      <div className="space-y-2 p-4">
        <div className="skeleton h-3 w-16 rounded" />
        <div className="skeleton h-3 w-3/4 rounded" />
      </div>
    </div>
  );
}
