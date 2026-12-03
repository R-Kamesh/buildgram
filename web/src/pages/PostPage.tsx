import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { Avatar } from "../components/Avatar";
import { BlurImage, srcSetFor } from "../components/BlurImage";
import { Caption } from "../components/Caption";
import { FollowButton } from "../components/FollowButton";
import { BackIcon, CommentIcon, DotsIcon, HeartIcon } from "../components/Icons";
import { Sentinel } from "../components/Sentinel";
import { useToast } from "../components/Toasts";
import { glowStyle, paletteOf, useAmbient } from "../lib/ambient";
import { ApiError, api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { ago, plural } from "../lib/format";
import { patchPost, useLike } from "../lib/posts";
import type { Comment, Page, Post } from "../lib/types";
import { NotFound } from "./NotFound";

export function PostPage() {
  const { id = "" } = useParams();
  const { user } = useAuth();
  const nav = useNavigate();
  const qc = useQueryClient();
  const toast = useToast();
  const like = useLike();
  const [body, setBody] = useState("");
  const [menu, setMenu] = useState(false);

  const post = useQuery({
    queryKey: ["post", id],
    queryFn: () => api<Post>(`/posts/${id}`),
    retry: (n, e) => !(e instanceof ApiError && e.status === 404) && n < 2,
  });
  const comments = useInfiniteQuery({
    queryKey: ["comments", id],
    queryFn: ({ pageParam }) => api<Page<Comment>>(`/posts/${id}/comments?limit=30${pageParam ? `&cursor=${pageParam}` : ""}`),
    initialPageParam: "",
    getNextPageParam: (p) => p.nextCursor || undefined,
    enabled: post.isSuccess,
  });
  const add = useMutation({
    mutationFn: (text: string) => api<Comment>(`/posts/${id}/comments`, { body: { body: text } }),
    onSuccess: (c) => {
      setBody("");
      qc.invalidateQueries({ queryKey: ["comments", id] });
      if (post.data) patchPost(qc, post.data.id, { commentCount: post.data.commentCount + 1 });
      void c;
    },
    onError: (e) => toast(e.message, "error"),
  });
  const delComment = useMutation({
    mutationFn: (cid: number) => api(`/comments/${cid}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["comments", id] });
      if (post.data) patchPost(qc, post.data.id, { commentCount: Math.max(0, post.data.commentCount - 1) });
      toast("Comment deleted");
    },
    onError: (e) => toast(e.message, "error"),
  });
  const delPost = useMutation({
    mutationFn: () => api(`/posts/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.invalidateQueries();
      toast("Post deleted");
      nav(`/${user!.username}`, { replace: true });
    },
    onError: (e) => toast(e.message, "error"),
  });

  const p = post.data;
  const pal = p ? paletteOf(p.media.blurhash) : null;
  useAmbient(pal);
  if (post.error instanceof ApiError && post.error.status === 404) return <NotFound what="post" />;
  const list = comments.data?.pages.flatMap((pg) => pg.items) ?? [];
  const mine = !!user && p?.author.id === user.id;
  const ratio = p?.media.width && p.media.height ? p.media.width / p.media.height : 1;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!user) return nav("/login");
    if (body.trim()) add.mutate(body.trim());
  };

  return (
    <div className="mx-auto max-w-[1180px] md:px-8 md:py-8">
      <button
        onClick={() => (history.length > 1 ? nav(-1) : nav("/explore"))}
        className="mb-4 hidden items-center gap-1 rounded-full py-1 pr-3 text-[14px] text-ink-2 transition-colors duration-200 hover:text-ink md:flex"
      >
        <BackIcon width={18} height={18} /> Back
      </button>
      <div className="md:grid md:grid-cols-[minmax(0,1.4fr)_minmax(340px,1fr)] md:items-start md:gap-8">
        <div className="relative isolate">
          {pal && <div className="post-glow hidden md:block" style={glowStyle(pal)} aria-hidden />}
          {p ? (
            <div className="overflow-hidden ring-1 ring-white/[.06] md:rounded-[24px] md:shadow-[0_30px_80px_-30px_rgba(0,0,0,.9)]">
            <BlurImage
                src={p.media.urls!.lg}
                srcSet={srcSetFor(p.media.urls)}
                sizes="(min-width: 768px) 620px, 100vw"
                blurhash={p.media.blurhash}
                alt={p.caption || `Post by ${p.author.displayName}`}
                eager
                ratio={Math.max(0.8, Math.min(ratio, 1.91))}
                className="w-full"
              />
            </div>
          ) : (
            <div className="skeleton aspect-square md:rounded-[24px]" />
          )}
        </div>

        <div className="flex min-h-0 flex-col md:sticky md:top-8 md:max-h-[min(86dvh,760px)] md:rounded-3xl md:border md:border-white/[.08] md:bg-panel/70 md:backdrop-blur-xl">
          {p && (
            <header className="flex items-center gap-3 border-b border-white/[.07] px-4 py-3.5">
              <Link to={`/${p.author.username}`} className="flex min-w-0 items-center gap-3">
                <Avatar user={p.author} size={36} />
                <span className="min-w-0">
                  <span className="block truncate text-[14px] font-semibold">{p.author.displayName}</span>
                  <span className="block truncate text-[13px] text-ink-3">@{p.author.username}</span>
                </span>
              </Link>
              <div className="relative ml-auto">
                {mine ? (
                  <>
                    <button onClick={() => setMenu(!menu)} className="grid h-9 w-9 place-items-center rounded-full transition-colors duration-200 hover:bg-white/[.08]" aria-label="Post options" aria-expanded={menu}>
                      <DotsIcon />
                    </button>
                    {menu && (
                      <div className="sheet-in absolute top-10 right-0 z-10 w-48 overflow-hidden rounded-xl border border-white/10 bg-panel shadow-[0_16px_40px_-12px_rgba(0,0,0,.8)]">
                        <button
                          onClick={() => confirm("Delete this post? This can't be undone.") && delPost.mutate()}
                          className="w-full px-4 py-3 text-left text-[14px] font-semibold text-rose hover:bg-white/[.05]"
                        >
                          Delete post
                        </button>
                      </div>
                    )}
                  </>
                ) : (
                  user && <FollowButtonFor username={p.author.username} />
                )}
              </div>
            </header>
          )}

          <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-4">
            {p?.caption && (
              <div className="flex gap-3">
                <Avatar user={p.author} size={32} />
                <p className="min-w-0 text-[14.5px] leading-[1.5] break-words text-ink-2">
                  <Link to={`/${p.author.username}`} className="mr-1.5 font-semibold text-ink">
                    {p.author.username}
                  </Link>
                  <Caption text={p.caption} />
                  <span className="mt-1 block text-[12.5px] text-ink-3">{ago(p.createdAt)}</span>
                </p>
              </div>
            )}
            {list.map((c) => (
              <div key={c.id} className="group flex gap-3">
                <Link to={`/${c.author.username}`}>
                  <Avatar user={c.author} size={32} />
                </Link>
                <p className="min-w-0 flex-1 text-[14.5px] leading-[1.5] break-words text-ink-2">
                  <Link to={`/${c.author.username}`} className="mr-1.5 font-semibold text-ink">
                    {c.author.username}
                  </Link>
                  {c.body}
                  <span className="mt-1 flex gap-3 text-[12.5px] text-ink-3">
                    {ago(c.createdAt)}
                    {user && (c.author.id === user.id || mine) && (
                      <button onClick={() => delComment.mutate(c.id)} className="opacity-0 group-hover:opacity-100 hover:text-rose focus-visible:opacity-100">
                        Delete
                      </button>
                    )}
                  </span>
                </p>
              </div>
            ))}
            {comments.isSuccess && list.length === 0 && !p?.caption && <p className="py-6 text-center text-[14px] text-ink-3">No comments yet.</p>}
            <Sentinel onVisible={() => comments.fetchNextPage()} disabled={!comments.hasNextPage || comments.isFetchingNextPage} />
          </div>

          {p && (
            <div className="border-t border-white/[.07] px-4 pt-2 pb-3">
              <div className="-ml-2 flex items-center">
                <button
                  onClick={() => (user ? like.mutate({ post: p, like: !p.likedByMe }) : nav("/login"))}
                  className={`grid h-10 w-10 place-items-center rounded-full transition-colors duration-200 hover:bg-white/[.06] ${p.likedByMe ? "text-rose" : ""}`}
                  aria-pressed={p.likedByMe}
                  aria-label={p.likedByMe ? "Unlike" : "Like"}
                >
                  <HeartIcon filled={p.likedByMe} />
                </button>
                <label htmlFor="comment" className="grid h-10 w-10 cursor-pointer place-items-center rounded-full transition-colors duration-200 hover:bg-white/[.06]" aria-label="Write a comment">
                  <CommentIcon />
                </label>
              </div>
              <p className="text-[14px] font-semibold">{plural(p.likeCount, "like")}</p>
              <p className="text-[12.5px] text-ink-3">{new Date(p.createdAt).toLocaleDateString(undefined, { dateStyle: "long" })}</p>
              <form onSubmit={submit} className="mt-3 flex items-center gap-2 rounded-full border border-white/10 bg-white/[.04] pl-4 transition-colors focus-within:border-cobalt">
                <input
                  id="comment"
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  maxLength={1000}
                  placeholder={user ? "Add a comment" : "Sign in to comment"}
                  className="h-10 min-w-0 flex-1 bg-transparent text-[14.5px] outline-none placeholder:text-ink-3"
                />
                <button disabled={!body.trim() || add.isPending} className="h-10 rounded-full px-4 text-[14px] font-semibold text-cobalt disabled:cursor-not-allowed disabled:opacity-40">
                  {add.isPending ? "Posting…" : "Post"}
                </button>
              </form>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function FollowButtonFor({ username }: { username: string }) {
  const u = useQuery({ queryKey: ["user", username.toLowerCase()], queryFn: () => api<import("../lib/types").UserView>(`/users/${username}`) });
  if (!u.data) return null;
  return <FollowButton username={username} following={u.data.isFollowing} followsYou={u.data.followsYou} size="sm" />;
}
