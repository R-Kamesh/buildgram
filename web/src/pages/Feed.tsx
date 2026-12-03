import { useInfiniteQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { Avatar } from "../components/Avatar";
import { LivePanel } from "../components/LivePanel";
import { PostCard, PostCardSkeleton } from "../components/PostCard";
import { Sentinel } from "../components/Sentinel";
import { Suggestions } from "../components/Suggestions";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { REPO_URL } from "../lib/config";
import type { Page, Post } from "../lib/types";

export function Feed() {
  const { user } = useAuth();
  const q = useInfiniteQuery({
    queryKey: ["feed"],
    queryFn: ({ pageParam }) => api<Page<Post>>(`/feed?limit=8${pageParam ? `&cursor=${pageParam}` : ""}`),
    initialPageParam: "",
    getNextPageParam: (p) => p.nextCursor || undefined,
  });
  const posts = q.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="mx-auto flex max-w-[1080px] justify-center gap-14 py-5 md:px-8 md:py-10">
      <div className="w-full max-w-[600px] space-y-12 md:space-y-16">
        {q.isLoading && [0, 1].map((i) => <PostCardSkeleton key={i} />)}
        {q.isError && (
          <div className="mx-3 rounded-2xl border border-rose/30 bg-rose/[.06] p-5 md:mx-0">
            <p className="font-semibold">Your feed didn't load</p>
            <p className="mt-1 text-[14px] text-ink-2">Check your connection, then try again.</p>
            <button onClick={() => q.refetch()} className="mt-3 h-9 rounded-full bg-pearl px-4 text-[14px] font-semibold text-void hover:bg-white">
              Try again
            </button>
          </div>
        )}
        {posts.map((p, i) => (
          <PostCard key={p.id} post={p} eager={i < 2} />
        ))}
        {q.isSuccess && posts.length === 0 && (
          <div className="mx-3 rounded-3xl border border-white/[.07] bg-white/[.03] p-6 md:mx-0">
            <h1 className="font-display text-[26px] font-semibold tracking-[-0.03em]">Your feed is empty</h1>
            <p className="mt-1 mb-5 text-ink-2">Follow a few people and their posts will show up here.</p>
            <Suggestions limit={8} title="Start with these" />
          </div>
        )}
        {q.isFetchingNextPage && <PostCardSkeleton />}
        <Sentinel onVisible={() => q.fetchNextPage()} disabled={!q.hasNextPage || q.isFetchingNextPage} />
        {q.isSuccess && posts.length > 0 && !q.hasNextPage && (
          <p className="pb-10 text-center text-[14px] text-ink-3">
            You're all caught up.{" "}
            <Link to="/explore" className="rounded font-medium text-cobalt hover:underline">
              Explore more posts
            </Link>
          </p>
        )}
      </div>

      <aside className="sticky top-10 hidden h-fit w-[310px] shrink-0 space-y-6 xl:block">
        {user && (
          <Link to={`/${user.username}`} className="flex items-center gap-3 rounded-2xl">
            <Avatar user={user} size={48} />
            <span className="min-w-0">
              <span className="block truncate font-semibold">{user.displayName}</span>
              <span className="block truncate text-[14px] text-ink-3">@{user.username}</span>
            </span>
          </Link>
        )}
        <LivePanel />
        <Suggestions limit={4} />
        <section className="rounded-2xl border border-white/[.07] p-4 text-[13px] leading-relaxed text-ink-3">
          <h2 className="mb-2 text-[14px] font-semibold text-ink">How this feed is built</h2>
          <p>
            A Go API writes new posts into each follower's Redis timeline and merges in popular accounts at read time. Likes and
            follows reach you over WebSockets.
          </p>
          <dl className="mt-3 grid grid-cols-2 gap-x-4 gap-y-2">
            <div>
              <dt>Throughput</dt>
              <dd className="font-display text-[18px] font-semibold text-ink tabular-nums">4,080 req/s</dd>
            </div>
            <div>
              <dt>p95 latency</dt>
              <dd className="font-display text-[18px] font-semibold text-ink tabular-nums">21 ms</dd>
            </div>
          </dl>
          <a href={REPO_URL} target="_blank" rel="noreferrer" className="mt-3 inline-block rounded font-medium text-cobalt hover:underline">
            Read the design notes on GitHub
          </a>
        </section>
      </aside>
    </div>
  );
}
