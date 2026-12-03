import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import type { UserView } from "../lib/types";
import { useToast } from "./Toasts";

export function FollowButton({
  username,
  following,
  followsYou = false,
  size = "md",
  onChange,
}: {
  username: string;
  following: boolean;
  followsYou?: boolean;
  size?: "sm" | "md";
  onChange?: (u: UserView) => void;
}) {
  const { user } = useAuth();
  const nav = useNavigate();
  const qc = useQueryClient();
  const toast = useToast();
  const m = useMutation({
    mutationFn: (follow: boolean) => api<UserView>(`/users/${username}/follow`, { method: follow ? "POST" : "DELETE" }),
    onSuccess: (u) => {
      qc.setQueryData(["user", username.toLowerCase()], u);
      qc.invalidateQueries({ queryKey: ["feed"] });
      qc.invalidateQueries({ queryKey: ["me"] });
      onChange?.(u);
    },
    onError: (e) => toast(e.message, "error"),
  });
  const on = m.isPending ? !!m.variables : following;
  const pad = size === "sm" ? "h-8 px-3.5 text-[13px]" : "h-10 px-5 text-[14px]";
  return (
    <button
      onClick={() => (user ? m.mutate(!on) : nav("/login"))}
      disabled={m.isPending}
      className={`${pad} shrink-0 rounded-full font-semibold transition-colors duration-200 disabled:cursor-progress disabled:opacity-70 ${
        on ? "border border-white/15 bg-white/[.04] text-ink hover:border-rose hover:text-rose" : "bg-pearl text-void hover:bg-white"
      }`}
    >
      {on ? "Following" : followsYou ? "Follow back" : "Follow"}
    </button>
  );
}
