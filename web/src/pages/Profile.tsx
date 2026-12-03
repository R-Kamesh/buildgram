import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { Avatar } from "../components/Avatar";
import { FollowButton } from "../components/FollowButton";
import { GridSkeleton, PostGrid } from "../components/PostGrid";
import { Sentinel } from "../components/Sentinel";
import { Sheet } from "../components/Sheet";
import { glowStyle, paletteOf, useAmbient } from "../lib/ambient";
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

  const p = u.data;
  const items = posts.data?.pages.flatMap((pg) => pg.items) ?? [];
  // Light the page with the avatar's colours, or the latest post's when there is no photo.
  const hash = p?.avatarBlurhash ?? items[0]?.media.blurhash;
  const pal = hash ? paletteOf(hash) : null;
  useAmbient(pal);
  if (u.error instanceof ApiError && u.error.status === 404) return <NotFound what="account" />;

  return (
    <div className="mx-auto max-w-[1120px] md:px-8 md:py-12">
      <header className="relative isolate px-4 pt-8 pb-8 md:px-2 md:pt-2 md:pb-12">
        {!p ? (
          <div className="flex items-center gap-6">
            <div className="skeleton h-[96px] w-[96px] rounded-full md:h-[148px] md:w-[148px]" />
            <div className="space-y-2.5">
              <div className="skeleton h-8 w-56 rounded" />
              <div className="skeleton h-4 w-28 rounded" />
            </div>
          </div>
        ) : (
          <div className="flex flex-col gap-6 md:flex-row md:items-center md:gap-12">
            <div className="relative w-fit">
              {pal && <div className="avatar-glow" style={glowStyle(pal)} aria-hidden />}
              <span className="md:hidden">
                <Avatar user={p} size={96} />
              </span>
              <span className="hidden md:block">
                <Avatar user={p} size={148} />
              </span>
            </div>
            <div className="min-w-0 flex-1">
              <h1 className="font-display text-[34px] leading-[1.02] font-semibold tracking-[-0.035em] break-words md:text-[56px]">{p.displayName}</h1>
              <p className="mt-1.5 flex flex-wrap items-center gap-2 text-ink-3">
                @{p.username}
                {p.followsYou && !p.isMe && <span className="rounded-full border border-white/10 px-2.5 py-0.5 text-[12.5px] text-ink-2">Follows you</span>}
              </p>
              {p.bio && <p className="mt-3 max-w-[60ch] text-[15.5px] leading-[1.6] whitespace-pre-line text-ink-2">{p.bio}</p>}
              <div className="mt-5 flex flex-wrap items-center gap-x-8 gap-y-4">
                <dl className="flex gap-6">
                  <Stat n={p.postsCount} label={p.postsCount === 1 ? "post" : "posts"} />
                  <button onClick={() => setList("followers")} className="rounded-lg text-left transition-opacity duration-200 hover:opacity-80">
                    <Stat n={p.followersCount} label={p.followersCount === 1 ? "follower" : "followers"} />
                  </button>
                  <button onClick={() => setList("following")} className="rounded-lg text-left transition-opacity duration-200 hover:opacity-80">
                    <Stat n={p.followingCount} label="following" />
                  </button>
                </dl>
                <div className="flex gap-2">
                  {p.isMe ? (
                    <>
                      <Link
                        to="/settings/profile"
                        className="grid h-10 place-items-center rounded-full border border-white/15 bg-white/[.04] px-5 text-[14px] font-semibold transition-colors duration-200 hover:border-white/30"
                      >
                        Edit profile
                      </Link>
                      <button
                        onClick={async () => {
                          await signOut();
                          nav("/login");
                        }}
                        className="h-10 rounded-full px-4 text-[14px] font-medium text-ink-2 transition-colors duration-200 hover:bg-white/[.06] hover:text-ink"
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
          </div>
        )}
      </header>

      <div className="px-1 md:px-0">
        {posts.isLoading && <GridSkeleton />}
        <PostGrid posts={items} />
        {posts.isSuccess && items.length === 0 && (
          <div className="rounded-3xl border border-dashed border-white/10 px-6 py-20 text-center">
            <p className="font-display text-[24px] font-semibold tracking-[-0.02em]">{p?.isMe ? "Share your first image" : "No posts yet"}</p>
            {p?.isMe && (
              <Link to="/new" className="mt-5 inline-grid h-11 place-items-center rounded-full bg-pearl px-6 font-semibold text-void transition-colors duration-200 hover:bg-white">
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
    <span className="block">
      <strong className="block font-display text-[22px] leading-none font-semibold tracking-[-0.02em] tabular-nums">{compact(n)}</strong>
      <span className="text-[13px] text-ink-3">{label}</span>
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
            <Link to={`/${u.username}`} onClick={onClose} className="flex items-center gap-3 rounded-xl p-2.5 transition-colors duration-200 hover:bg-white/[.05]">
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
