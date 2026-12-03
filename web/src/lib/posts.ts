import { useMutation, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { api } from "./api";
import type { Page, Post } from "./types";

type LikeState = { liked: boolean; likeCount: number };

// patchPost updates one post wherever it is cached (feed, explore, profile grids, detail).
export function patchPost(qc: ReturnType<typeof useQueryClient>, id: number, patch: Partial<Post>) {
  qc.setQueriesData<InfiniteData<Page<Post>> | Post>({ predicate: () => true }, (old) => {
    if (!old || typeof old !== "object") return old;
    if ("pages" in old && Array.isArray(old.pages)) {
      return {
        ...old,
        pages: old.pages.map((pg) =>
          pg && Array.isArray(pg.items) && pg.items.some((p) => p?.id === id && "media" in p)
            ? { ...pg, items: pg.items.map((p) => (p.id === id ? { ...p, ...patch } : p)) }
            : pg,
        ),
      };
    }
    if ("id" in old && (old as Post).id === id && "media" in old) return { ...old, ...patch };
    return old;
  });
}

export function useLike() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ post, like }: { post: Post; like: boolean }) =>
      api<LikeState>(`/posts/${post.id}/like`, { method: like ? "POST" : "DELETE" }),
    onMutate: ({ post, like }) => {
      if (post.likedByMe === like) return;
      patchPost(qc, post.id, { likedByMe: like, likeCount: post.likeCount + (like ? 1 : -1) });
    },
    onSuccess: (s, { post }) => patchPost(qc, post.id, { likedByMe: s.liked, likeCount: s.likeCount }),
    onError: (_e, { post }) => patchPost(qc, post.id, { likedByMe: post.likedByMe, likeCount: post.likeCount }),
  });
}
