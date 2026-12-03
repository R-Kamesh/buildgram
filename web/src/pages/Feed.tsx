import { useInfiniteQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { Avatar } from "../components/Avatar";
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
    <div className="mx-auto flex max-w-[1000px] justify-center gap-12 md:px-6 md:py-8">
      <div className="w-full max-w-[560px] space-y-0 md:space-y-6">
        {q.isLoading && [0, 1].map((i) => <PostCardSkeleton key={i} />)}
        {q.isError && <p className="p-8 text-center text-ink-2">Your feed didn't load. Refresh the page to try again.</p>}
        {posts.map((p, i) => (
          <PostCard key={p.id} post={p} eager={i < 2} />
        ))}
        {q.isSuccess && posts.length === 0 && (
          <div className="bg-panel p-6 md:rounded-2xl md:border md:border-line">
            <h1 className="font-display text-[24px] font-semibold tracking-[-0.02em]">Your feed is empty</h1>
            <p className="mt-1 mb-5 text-ink-2">Follow a few people and their posts will show up here.</p>
            <Suggestions limit={8} title="Start with these" />
          </div>
        )}
        {q.isFetchingNextPage && <PostCardSkeleton />}
        <Sentinel onVisible={() => q.fetchNextPage()} disabled={!q.hasNextPage || q.isFetchingNextPage} />
        {q.isSuccess && posts.length > 0 && !q.hasNextPage && (
          <p className="py-10 text-center text-[14px] text-ink-3">
            You're all caught up.{" "}
            <Link to="/explore" className="font-medium text-cobalt hover:underline">
              Explore more posts
            </Link>
          </p>
        )}
      </div>

      <aside className="sticky top-8 hidden h-fit w-[300px] shrink-0 xl:block">
        {user && (
          <Link to={`/${user.username}`} className="mb-6 flex items-center gap-3">
            <Avatar user={user} size={48} />
            <span className="min-w-0">
              <span className="block truncate font-semibold">{user.displayName}</span>
              <span className="block truncate text-[14px] text-ink-3">@{user.username}</span>
            </span>
          </Link>
        )}
        <Suggestions />
        <p className="mt-8 text-[12.5px] leading-relaxed text-ink-3">
          BuildGram is a portfolio project: a Go API with a hybrid push/pull feed on Redis, PostgreSQL, and live updates over
          WebSockets.{" "}
          <a href={REPO_URL} target="_blank" rel="noreferrer" className="underline hover:text-ink">
            See how it works
          </a>
        </p>
      </aside>
    </div>
  );
}
