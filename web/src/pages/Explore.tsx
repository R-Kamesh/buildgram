import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { Avatar } from "../components/Avatar";
import { CloseIcon, SearchIcon } from "../components/Icons";
import { GridSkeleton, PostGrid } from "../components/PostGrid";
import { Sentinel } from "../components/Sentinel";
import { api } from "../lib/api";
import type { Page, Post, UserMini } from "../lib/types";

export function Explore() {
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const [text, setText] = useState(q);
  useEffect(() => setText(q), [q]);
  useEffect(() => {
    const t = setTimeout(() => {
      if (text.trim() !== q) setParams(text.trim() ? { q: text.trim() } : {}, { replace: true });
    }, 280);
    return () => clearTimeout(t);
  }, [text, q, setParams]);

  return (
    <div className="mx-auto max-w-[960px] md:px-6 md:py-8">
      <div className="sticky top-14 z-20 bg-paper/90 px-3 py-3 backdrop-blur md:static md:mb-6 md:bg-transparent md:p-0">
        <label className="relative block">
          <span className="sr-only">Search people and posts</span>
          <SearchIcon className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-ink-3" width={20} height={20} />
          <input
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="Search people, #tags or words"
            className="h-12 w-full rounded-xl border border-line bg-panel pr-11 pl-11 text-[15px] outline-none focus:border-cobalt focus:ring-4 focus:ring-cobalt/10"
          />
          {text && (
            <button
              onClick={() => setText("")}
              className="absolute top-1/2 right-2 grid h-8 w-8 -translate-y-1/2 place-items-center rounded-full text-ink-3 hover:bg-line-2"
              aria-label="Clear search"
            >
              <CloseIcon width={18} height={18} />
            </button>
          )}
        </label>
      </div>
      {q.length >= 2 ? <Results q={q} /> : <Trending />}
    </div>
  );
}

function Trending() {
  const q = useInfiniteQuery({
    queryKey: ["explore"],
    queryFn: ({ pageParam }) => api<Page<Post>>(`/explore?limit=30${pageParam ? `&cursor=${pageParam}` : ""}`),
    initialPageParam: "",
    getNextPageParam: (p) => p.nextCursor || undefined,
  });
  const posts = q.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <>
      {q.isLoading && <GridSkeleton n={12} />}
      <PostGrid posts={posts} feature />
      {q.isSuccess && posts.length === 0 && <p className="p-10 text-center text-ink-2">Nothing posted this month yet.</p>}
      <Sentinel onVisible={() => q.fetchNextPage()} disabled={!q.hasNextPage || q.isFetchingNextPage} />
    </>
  );
}

function Results({ q }: { q: string }) {
  const r = useQuery({
    queryKey: ["search", q],
    queryFn: () => api<{ users: UserMini[]; posts: Post[] }>(`/search?q=${encodeURIComponent(q)}`),
    placeholderData: (prev) => prev,
  });
  if (r.isLoading) return <GridSkeleton n={6} />;
  const users = r.data?.users ?? [];
  const posts = r.data?.posts ?? [];
  if (!users.length && !posts.length)
    return (
      <p className="px-4 py-16 text-center text-ink-2">
        Nothing matches “{q}”. Try a username or a tag like{" "}
        <Link to="/explore?q=%23sunset" className="font-medium text-cobalt">
          #sunset
        </Link>
        .
      </p>
    );
  return (
    <div className={`space-y-8 transition-opacity ${r.isPlaceholderData ? "opacity-60" : ""}`}>
      {users.length > 0 && (
        <section className="px-3 md:px-0">
          <h2 className="mb-2 text-[14px] font-semibold text-ink-2">People</h2>
          <ul className="grid gap-1 sm:grid-cols-2">
            {users.map((u) => (
              <li key={u.id}>
                <Link to={`/${u.username}`} className="flex items-center gap-3 rounded-xl p-2 hover:bg-panel">
                  <Avatar user={u} size={44} />
                  <span className="min-w-0">
                    <span className="block truncate font-semibold">{u.displayName}</span>
                    <span className="block truncate text-[14px] text-ink-3">@{u.username}</span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      {posts.length > 0 && (
        <section>
          <h2 className="mb-2 px-3 text-[14px] font-semibold text-ink-2 md:px-0">Posts</h2>
          <PostGrid posts={posts} />
        </section>
      )}
    </div>
  );
}
