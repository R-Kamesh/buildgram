import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { Link } from "react-router";
import { Avatar } from "../components/Avatar";
import { BlurImage } from "../components/BlurImage";
import { Sentinel } from "../components/Sentinel";
import { api } from "../lib/api";
import { ago } from "../lib/format";
import type { Notification, Page } from "../lib/types";

const text = { like: "liked your post.", comment: "commented on your post.", follow: "started following you." };

function bucket(iso: string) {
  const h = (Date.now() - new Date(iso).getTime()) / 36e5;
  return h < 24 ? "Today" : h < 24 * 7 ? "This week" : "Earlier";
}

export function Notifications() {
  const qc = useQueryClient();
  const q = useInfiniteQuery({
    queryKey: ["notifications"],
    queryFn: ({ pageParam }) => api<Page<Notification>>(`/notifications?limit=40${pageParam ? `&cursor=${pageParam}` : ""}`),
    initialPageParam: "",
    getNextPageParam: (p) => p.nextCursor || undefined,
  });
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  const newest = items[0]?.id;
  const markRead = useMutation({
    mutationFn: (upTo: number) => api("/notifications/read", { body: { upTo } }),
    onSuccess: () => qc.setQueryData(["unread"], { count: 0 }),
  });
  const { mutate } = markRead;
  useEffect(() => {
    if (newest && items.some((n) => !n.read)) {
      const t = setTimeout(() => mutate(newest), 1200);
      return () => clearTimeout(t);
    }
  }, [newest, items, mutate]);

  const byBucket = new Map<string, Notification[]>([["Today", []], ["This week", []], ["Earlier", []]]);
  for (const n of items) byBucket.get(bucket(n.createdAt))!.push(n);
  const groups = [...byBucket].filter(([, list]) => list.length > 0);

  return (
    <div className="mx-auto max-w-[620px] px-2 py-6 md:px-6 md:py-10">
      <h1 className="mb-5 px-2 font-display text-[36px] leading-none font-semibold tracking-[-0.04em] md:text-[44px]">Activity</h1>
      {q.isLoading &&
        Array.from({ length: 6 }, (_, i) => (
          <div key={i} className="flex items-center gap-3 p-3">
            <div className="skeleton h-11 w-11 rounded-full" />
            <div className="skeleton h-3.5 w-2/3 rounded" />
          </div>
        ))}
      {q.isError && (
        <p className="px-2 py-12 text-ink-2">
          Activity didn't load.{" "}
          <button onClick={() => q.refetch()} className="rounded font-semibold text-cobalt hover:underline">
            Try again
          </button>
        </p>
      )}
      {q.isSuccess && items.length === 0 && (
        <p className="px-2 py-12 text-ink-2">When people like, comment on, or follow you, it shows up here.</p>
      )}
      {groups.map(([label, list]) => (
        <section key={label} className="mb-4">
          <h2 className="px-2 pt-3 pb-1.5 text-[13px] font-semibold text-ink-3">{label}</h2>
          <ul>
            {list.map((n) => (
              <li key={n.id} className={`relative flex items-center gap-3 rounded-2xl p-2.5 transition-colors duration-200 hover:bg-white/[.04] ${n.read ? "" : "bg-cobalt-soft/50"}`}>
                <Link to={`/${n.actor.username}`}>
                  <Avatar user={n.actor} size={44} />
                </Link>
                <p className="min-w-0 flex-1 text-[14.5px] leading-[1.45] text-ink-2">
                  <Link to={`/${n.actor.username}`} className="rounded font-semibold text-ink">
                    {n.actor.username}
                  </Link>{" "}
                  {text[n.kind]} <span className="text-ink-3">{ago(n.createdAt)}</span>
                </p>
                {n.postId && n.postThumb && (
                  <Link to={`/p/${n.postId}`} className="shrink-0" aria-label="Open post">
                    <BlurImage src={n.postThumb} alt="" eager className="h-11 w-11 rounded-lg" />
                  </Link>
                )}
              </li>
            ))}
          </ul>
        </section>
      ))}
      <Sentinel onVisible={() => q.fetchNextPage()} disabled={!q.hasNextPage || q.isFetchingNextPage} />
    </div>
  );
}
