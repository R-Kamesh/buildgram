import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { Avatar } from "../components/Avatar";
import { FollowButton } from "../components/FollowButton";
import { GridSkeleton, PostGrid } from "../components/PostGrid";
import { Sentinel } from "../components/Sentinel";
import { Sheet } from "../components/Sheet";
import { ApiError, api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { compact } from "../lib/format";
import type { Page, Post, UserMini, UserView } from "../lib/types";
import { NotFound } from "./NotFound";

export function Profile() {
  const { username = "" } = useParams();
  const { signOut } = useAuth();
  const nav = useNavigate();
  const [list, setList] = useState<"followers" | "following" | null>(null);
  const u = useQuery({
    queryKey: ["user", username.toLowerCase()],
    queryFn: () => api<UserView>(`/users/${username}`),
    retry: (n, e) => !(e instanceof ApiError && e.status === 404) && n < 2,
  });
  const posts = useInfiniteQuery({
    queryKey: ["user-posts", username.toLowerCase()],
    queryFn: ({ pageParam }) => api<Page<Post>>(`/users/${username}/posts?limit=24${pageParam ? `&cursor=${pageParam}` : ""}`),
    initialPageParam: "",
    getNextPageParam: (p) => p.nextCursor || undefined,
    enabled: u.isSuccess,
  });

  if (u.error instanceof ApiError && u.error.status === 404) return <NotFound what="account" />;
  const p = u.data;
  const items = posts.data?.pages.flatMap((pg) => pg.items) ?? [];

  return (
    <div className="mx-auto max-w-[960px] md:px-6 md:py-10">
      <header className="px-4 pt-6 pb-6 md:px-2 md:pt-0 md:pb-10">
        {!p ? (
          <div className="flex items-center gap-6">
            <div className="skeleton h-[88px] w-[88px] rounded-full md:h-[132px] md:w-[132px]" />
            <div className="space-y-2.5">
              <div className="skeleton h-6 w-44 rounded" />
              <div className="skeleton h-4 w-28 rounded" />
            </div>
          </div>
        ) : (
          <div className="flex flex-col gap-5 md:flex-row md:items-center md:gap-10">
            <div className="flex items-center gap-5">
              <span className="md:hidden">
                <Avatar user={p} size={88} />
              </span>
              <span className="hidden md:block">
                <Avatar user={p} size={132} />
              </span>
              <div className="min-w-0 md:hidden">
                <h1 className="truncate font-display text-[26px] leading-tight font-semibold tracking-[-0.025em]">{p.displayName}</h1>
                <p className="text-ink-3">@{p.username}</p>
              </div>
            </div>
            <div className="min-w-0 flex-1">
              <div className="hidden items-baseline gap-3 md:flex">
                <h1 className="truncate font-display text-[36px] leading-tight font-semibold tracking-[-0.03em]">{p.displayName}</h1>
                <span className="text-ink-3">@{p.username}</span>
                {p.followsYou && !p.isMe && <span className="rounded-md bg-line-2 px-2 py-0.5 text-[12.5px] text-ink-2">Follows you</span>}
              </div>
              <dl className="mt-1 flex gap-6 text-[15px] md:mt-3">
                <Stat n={p.postsCount} label={p.postsCount === 1 ? "post" : "posts"} />
                <button onClick={() => setList("followers")} className="hover:underline">
                  <Stat n={p.followersCount} label={p.followersCount === 1 ? "follower" : "followers"} />
                </button>
                <button onClick={() => setList("following")} className="hover:underline">
                  <Stat n={p.followingCount} label="following" />
                </button>
              </dl>
              {p.bio && <p className="mt-3 max-w-[52ch] text-[15px] whitespace-pre-line">{p.bio}</p>}
              <div className="mt-4 flex gap-2">
                {p.isMe ? (
                  <>
                    <Link to="/settings/profile" className="grid h-10 place-items-center rounded-full border border-line bg-panel px-5 text-[14px] font-semibold hover:border-ink-3">
                      Edit profile
                    </Link>
                    <button
                      onClick={async () => {
                        await signOut();
                        nav("/login");
                      }}
                      className="h-10 rounded-full px-4 text-[14px] font-medium text-ink-2 hover:bg-line-2"
                    >
                      Sign out
                    </button>
                  </>
                ) : (
                  <FollowButton username={p.username} following={p.isFollowing} followsYou={p.followsYou} />
                )}
              </div>
            </div>
          </div>
        )}
      </header>

      <div className="border-t border-line pt-0.5 md:pt-6">
        {posts.isLoading && <GridSkeleton />}
        <PostGrid posts={items} />
        {posts.isSuccess && items.length === 0 && (
          <div className="px-6 py-20 text-center">
            <p className="font-display text-[22px] font-semibold">{p?.isMe ? "Share your first image" : "No posts yet"}</p>
            {p?.isMe && (
              <Link to="/new" className="mt-4 inline-grid h-11 place-items-center rounded-full bg-cobalt px-6 font-semibold text-white hover:bg-cobalt-2">
                Create a post
              </Link>
            )}
          </div>
        )}
        <Sentinel onVisible={() => posts.fetchNextPage()} disabled={!posts.hasNextPage || posts.isFetchingNextPage} />
      </div>

      {list && p && <PeopleSheet username={p.username} kind={list} onClose={() => setList(null)} />}
    </div>
  );
}

function Stat({ n, label }: { n: number; label: string }) {
  return (
    <span>
      <strong className="font-semibold">{compact(n)}</strong> <span className="text-ink-2">{label}</span>
    </span>
  );
}

function PeopleSheet({ username, kind, onClose }: { username: string; kind: "followers" | "following"; onClose: () => void }) {
  const q = useInfiniteQuery({
    queryKey: [kind, username.toLowerCase()],
    queryFn: ({ pageParam }) => api<Page<UserMini>>(`/users/${username}/${kind}?limit=50${pageParam ? `&cursor=${pageParam}` : ""}`),
    initialPageParam: "",
    getNextPageParam: (p) => p.nextCursor || undefined,
  });
  const people = q.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <Sheet title={kind === "followers" ? "Followers" : "Following"} onClose={onClose}>
      <ul className="p-2">
        {people.map((u) => (
          <li key={u.id}>
            <Link to={`/${u.username}`} onClick={onClose} className="flex items-center gap-3 rounded-xl p-2.5 hover:bg-line-2">
              <Avatar user={u} size={44} />
              <span className="min-w-0">
                <span className="block truncate font-semibold">{u.displayName}</span>
                <span className="block truncate text-[14px] text-ink-3">@{u.username}</span>
              </span>
            </Link>
          </li>
        ))}
        {q.isSuccess && people.length === 0 && <li className="p-8 text-center text-ink-2">No one yet.</li>}
        <Sentinel onVisible={() => q.fetchNextPage()} disabled={!q.hasNextPage || q.isFetchingNextPage} />
      </ul>
    </Sheet>
  );
}
