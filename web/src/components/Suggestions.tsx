import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { api } from "../lib/api";
import type { UserMini } from "../lib/types";
import { Avatar } from "./Avatar";
import { FollowButton } from "./FollowButton";

export function Suggestions({ limit = 6, title = "People to follow" }: { limit?: number; title?: string }) {
  const q = useQuery({
    queryKey: ["suggested", limit],
    queryFn: () => api<{ items: UserMini[] }>(`/users/suggested?limit=${limit}`),
    staleTime: 60_000,
  });
  const items = q.data?.items ?? [];
  if (!q.isLoading && items.length === 0) return null;
  return (
    <section>
      <h2 className="mb-2 text-[14px] font-semibold text-ink-2">{title}</h2>
      <ul className="space-y-0.5">
        {q.isLoading &&
          Array.from({ length: 4 }, (_, i) => (
            <li key={i} className="flex items-center gap-3 py-2">
              <div className="skeleton h-10 w-10 rounded-full" />
              <div className="skeleton h-3 w-28 rounded" />
            </li>
          ))}
        {items.map((u) => (
          <li key={u.id} className="flex items-center gap-3 py-2">
            <Link to={`/${u.username}`} className="flex min-w-0 flex-1 items-center gap-3">
              <Avatar user={u} size={40} />
              <span className="min-w-0">
                <span className="block truncate text-[14px] font-semibold">{u.displayName}</span>
                <span className="block truncate text-[13px] text-ink-3">@{u.username}</span>
              </span>
            </Link>
            <FollowButton username={u.username} following={false} size="sm" />
          </li>
        ))}
      </ul>
    </section>
  );
}
