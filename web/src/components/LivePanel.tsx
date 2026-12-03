import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { api } from "../lib/api";
import { ago } from "../lib/format";
import type { Notification, Page } from "../lib/types";
import { Avatar } from "./Avatar";

const verb = { like: "liked your post", comment: "commented", follow: "followed you" };

// LivePanel shows the latest activity; the shell refetches it whenever the WebSocket delivers a notification.
export function LivePanel() {
  const q = useQuery({
    queryKey: ["notifications", "live"],
    queryFn: () => api<Page<Notification>>("/notifications?limit=5"),
  });
  const items = q.data?.items ?? [];
  return (
    <section className="rounded-2xl border border-white/[.07] bg-white/[.03] p-4" aria-labelledby="live-h">
      <div className="mb-3 flex items-center gap-2">
        <span className="live-dot h-2 w-2 rounded-full bg-ok" aria-hidden />
        <h2 id="live-h" className="text-[14px] font-semibold">
          Live activity
        </h2>
        <Link to="/notifications" className="ml-auto rounded text-[13px] text-ink-3 transition-colors duration-200 hover:text-ink">
          See all
        </Link>
      </div>
      {q.isLoading && (
        <ul className="space-y-3" aria-hidden>
          {[0, 1, 2].map((i) => (
            <li key={i} className="flex items-center gap-3">
              <div className="skeleton h-8 w-8 rounded-full" />
              <div className="skeleton h-3 w-40 rounded" />
            </li>
          ))}
        </ul>
      )}
      {q.isError && <p className="text-[13.5px] text-ink-3">Activity didn't load. It retries when the next event arrives.</p>}
      {q.isSuccess && items.length === 0 && (
        <p className="text-[13.5px] leading-relaxed text-ink-3">Likes, comments and follows appear here the moment they happen.</p>
      )}
      <ul className="space-y-1">
        {items.map((n) => (
          <li key={n.id}>
            <Link
              to={n.postId ? `/p/${n.postId}` : `/${n.actor.username}`}
              className="-mx-2 flex items-center gap-3 rounded-xl px-2 py-1.5 transition-colors duration-200 hover:bg-white/[.05]"
            >
              <Avatar user={n.actor} size={32} />
              <span className="min-w-0 flex-1 text-[13.5px] leading-snug text-ink-2">
                <span className="font-semibold text-ink">{n.actor.username}</span> {verb[n.kind]}
              </span>
              <span className="text-[12px] text-ink-3 tabular-nums">{ago(n.createdAt)}</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
