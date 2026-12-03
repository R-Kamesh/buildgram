import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { connectLive, disconnectLive, onLive } from "../lib/live";
import type { Notification } from "../lib/types";
import { AmbientBackdrop } from "../lib/ambient";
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
      <AmbientBackdrop />
      {/* Desktop rail */}
      <nav
        aria-label="Main"
        className="glass fixed inset-y-0 left-0 z-30 hidden w-[76px] flex-col border-r border-white/[.06] px-3 py-6 md:flex lg:w-[232px] lg:px-4"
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
                  `group relative flex items-center gap-3.5 rounded-xl px-2.5 py-2.5 text-[15px] transition-colors duration-200 hover:bg-white/[.06] hover:text-ink ${
                    isActive ? "bg-white/[.07] font-semibold text-ink" : "text-ink-2"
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
                  `flex items-center gap-3.5 rounded-xl px-2.5 py-2.5 text-[15px] transition-colors duration-200 hover:bg-white/[.06] hover:text-ink ${isActive ? "bg-white/[.07] font-semibold" : "text-ink-2"}`
                }
              >
                <Avatar user={user} size={24} />
                <span className="hidden lg:inline">Profile</span>
              </NavLink>
            </li>
          )}
        </ul>
        <div className="mt-auto space-y-4">
          <p className="hidden items-center gap-2 px-2.5 text-[12.5px] text-ink-3 lg:flex">
            <span className="live-dot h-2 w-2 rounded-full bg-ok" aria-hidden />
            {user ? "Live updates on" : "Browsing as a guest"}
          </p>
          {!user && (
            <Link to="/login" className="block rounded-xl bg-pearl px-3 py-2.5 text-center text-[15px] font-semibold text-void transition-colors hover:bg-white">
              <span className="hidden lg:inline">Sign in</span>
              <span className="lg:hidden">In</span>
            </Link>
          )}
        </div>
      </nav>

      {/* Mobile top bar */}
      <header className="glass sticky top-0 z-30 flex h-14 items-center border-b border-white/[.06] px-4 md:hidden">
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
            <Link to="/login" className="rounded-full bg-pearl px-4 py-1.5 text-sm font-semibold text-void">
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
        className="glass fixed inset-x-0 bottom-0 z-30 flex h-16 items-stretch border-t border-white/[.06] pb-[env(safe-area-inset-bottom)] md:hidden"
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
    <span className="absolute -top-1.5 -right-2 grid h-[18px] min-w-[18px] place-items-center rounded-full bg-rose px-1 text-[11px] font-bold text-void ring-2 ring-paper">
      {n > 99 ? "99+" : n}
    </span>
  );
}

export function Logo({ size = 30 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden className="shrink-0">
      <rect width="64" height="64" rx="18" fill="#F2F3F5" />
      <rect x="13" y="13" width="17" height="17" rx="5" fill="#15171C" />
      <rect x="34" y="13" width="17" height="17" rx="8.5" fill="#15171C" opacity=".35" />
      <rect x="13" y="34" width="17" height="17" rx="8.5" fill="#15171C" opacity=".35" />
      <rect x="34" y="34" width="17" height="17" rx="5" fill="#FF5C7E" />
    </svg>
  );
}
