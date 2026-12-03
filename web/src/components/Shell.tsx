import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { connectLive, disconnectLive, onLive } from "../lib/live";
import type { Notification } from "../lib/types";
import { Avatar } from "./Avatar";
import { BellIcon, CompassIcon, HomeIcon, PlusIcon } from "./Icons";
import { useToast } from "./Toasts";

const verb = { like: "liked your post", comment: "commented on your post", follow: "started following you" };

function useLiveUpdates() {
  const { user } = useAuth();
  const qc = useQueryClient();
  const toast = useToast();
  useEffect(() => {
    if (!user) return;
    connectLive();
    const off = onLive((type, data) => {
      if (type === "notification") {
        const n = data as Notification;
        qc.invalidateQueries({ queryKey: ["unread"] });
        qc.invalidateQueries({ queryKey: ["notifications"] });
        if (n.postId) {
          qc.invalidateQueries({ queryKey: ["post", String(n.postId)] });
          if (n.kind === "comment") qc.invalidateQueries({ queryKey: ["comments", String(n.postId)] });
        }
        toast(`${n.actor.username} ${verb[n.kind]}`);
      }
      if (type === "media.ready" || type === "media.failed") qc.setQueryData(["media", (data as { id: string }).id], data);
    });
    return () => {
      off();
      disconnectLive();
    };
  }, [user, qc, toast]);
}

export function Shell() {
  const { user } = useAuth();
  const loc = useLocation();
  useLiveUpdates();
  const unread = useQuery({
    queryKey: ["unread"],
    queryFn: () => api<{ count: number }>("/notifications/unread-count"),
    enabled: !!user,
    refetchInterval: 120_000,
  });
  const count = unread.data?.count ?? 0;

  const items = [
    { to: "/", label: "Home", icon: HomeIcon, auth: true },
    { to: "/explore", label: "Explore", icon: CompassIcon, auth: false },
    { to: "/new", label: "Create", icon: PlusIcon, auth: true },
    { to: "/notifications", label: "Activity", icon: BellIcon, auth: true, badge: count },
  ].filter((i) => user || !i.auth);

  return (
    <div className="min-h-dvh md:pl-[76px] lg:pl-[232px]">
      {/* Desktop rail */}
      <nav
        aria-label="Main"
        className="fixed inset-y-0 left-0 z-30 hidden w-[76px] flex-col border-r border-line bg-panel px-3 py-6 md:flex lg:w-[232px] lg:px-4"
      >
        <Link to="/" className="mb-8 flex items-center gap-2.5 px-2.5">
          <Logo />
          <span className="wordmark hidden text-[26px] leading-none lg:inline">buildgram</span>
        </Link>
        <ul className="flex flex-col gap-1">
          {items.map(({ to, label, icon: Icon, badge }) => (
            <li key={to}>
              <NavLink
                to={to}
                end={to === "/"}
                className={({ isActive }) =>
                  `group relative flex items-center gap-3.5 rounded-xl px-2.5 py-2.5 text-[15px] transition-colors hover:bg-line-2 ${
                    isActive ? "font-semibold text-ink" : "text-ink-2"
                  }`
                }
              >
                {({ isActive }) => (
                  <>
                    <span className="relative">
                      <Icon filled={isActive} />
                      {!!badge && <Badge n={badge} />}
                    </span>
                    <span className="hidden lg:inline">{label}</span>
                  </>
                )}
              </NavLink>
            </li>
          ))}
          {user && (
            <li>
              <NavLink
                to={`/${user.username}`}
                className={({ isActive }) =>
                  `flex items-center gap-3.5 rounded-xl px-2.5 py-2.5 text-[15px] hover:bg-line-2 ${isActive ? "font-semibold" : "text-ink-2"}`
                }
              >
                <Avatar user={user} size={24} />
                <span className="hidden lg:inline">Profile</span>
              </NavLink>
            </li>
          )}
        </ul>
        <div className="mt-auto">
          {!user && (
            <Link to="/login" className="block rounded-xl bg-cobalt px-3 py-2.5 text-center text-[15px] font-semibold text-white hover:bg-cobalt-2">
              <span className="hidden lg:inline">Sign in</span>
              <span className="lg:hidden">In</span>
            </Link>
          )}
        </div>
      </nav>

      {/* Mobile top bar */}
      <header className="sticky top-0 z-30 flex h-14 items-center border-b border-line bg-panel/90 px-4 backdrop-blur md:hidden">
        <Link to="/" className="flex items-center gap-2">
          <Logo size={26} />
          <span className="wordmark text-[23px] leading-none">buildgram</span>
        </Link>
        <div className="ml-auto">
          {user ? (
            <Link to="/notifications" className="relative grid h-10 w-10 place-items-center" aria-label={`Activity${count ? `, ${count} new` : ""}`}>
              <BellIcon filled={loc.pathname === "/notifications"} />
              {!!count && <Badge n={count} />}
            </Link>
          ) : (
            <Link to="/login" className="rounded-full bg-cobalt px-4 py-1.5 text-sm font-semibold text-white">
              Sign in
            </Link>
          )}
        </div>
      </header>

      <main className="pb-20 md:pb-0">
        <Outlet />
      </main>

      {/* Mobile tab bar */}
      <nav
        aria-label="Main"
        className="fixed inset-x-0 bottom-0 z-30 flex h-16 items-stretch border-t border-line bg-panel/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden"
      >
        {items
          .filter((i) => i.to !== "/notifications")
          .map(({ to, label, icon: Icon }) => (
            <NavLink key={to} to={to} end={to === "/"} className="grid flex-1 place-items-center" aria-label={label}>
              {({ isActive }) => <Icon filled={isActive} className={isActive ? "text-ink" : "text-ink-2"} />}
            </NavLink>
          ))}
        {user && (
          <NavLink to={`/${user.username}`} className="grid flex-1 place-items-center" aria-label="Profile">
            <Avatar user={user} size={26} />
          </NavLink>
        )}
      </nav>
    </div>
  );
}

function Badge({ n }: { n: number }) {
  return (
    <span className="absolute -top-1.5 -right-2 grid h-[18px] min-w-[18px] place-items-center rounded-full bg-rose px-1 text-[11px] font-bold text-white ring-2 ring-panel">
      {n > 99 ? "99+" : n}
    </span>
  );
}

export function Logo({ size = 30 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden className="shrink-0">
      <rect width="64" height="64" rx="16" fill="#2E44D9" />
      <rect x="14" y="14" width="16" height="16" rx="4" fill="#fff" />
      <rect x="34" y="14" width="16" height="16" rx="8" fill="#fff" opacity=".7" />
      <rect x="14" y="34" width="16" height="16" rx="8" fill="#fff" opacity=".7" />
      <rect x="34" y="34" width="16" height="16" rx="4" fill="#E8446A" />
    </svg>
  );
}
