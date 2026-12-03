import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { api, refreshSession, setAuthHandlers, setToken } from "./api";
import type { AuthResponse, UserView } from "./types";

interface AuthState {
  user: UserView | null;
  ready: boolean;
  signIn: (login: string, password: string) => Promise<void>;
  register: (f: { username: string; email: string; password: string; displayName: string }) => Promise<void>;
  signOut: () => Promise<void>;
  setUser: (u: UserView) => void;
}

const Ctx = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<UserView | null>(null);
  const [ready, setReady] = useState(false);
  const qc = useQueryClient();

  const accept = useCallback((r: AuthResponse) => {
    setToken(r.accessToken);
    setUser(r.user);
  }, []);

  useEffect(() => {
    setAuthHandlers({ signedOut: () => setUser(null), refreshed: (r) => setUser(r.user) });
    // Restore the session from the httpOnly refresh cookie.
    refreshSession().finally(() => setReady(true));
  }, []);

  // Refresh a minute before the access token expires, so requests rarely see a 401.
  useEffect(() => {
    if (!user) return;
    const id = setInterval(() => void refreshSession(), 13 * 60 * 1000);
    return () => clearInterval(id);
  }, [user]);

  const value = useMemo<AuthState>(
    () => ({
      user,
      ready,
      setUser,
      signIn: async (login, password) => {
        accept(await api<AuthResponse>("/auth/login", { body: { login, password } }));
        qc.clear();
      },
      register: async (f) => {
        accept(await api<AuthResponse>("/auth/register", { body: f }));
        qc.clear();
      },
      signOut: async () => {
        await api("/auth/logout", { method: "POST" }).catch(() => {});
        setToken(null);
        setUser(null);
        qc.clear();
      },
    }),
    [user, ready, accept, qc],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth() {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth outside AuthProvider");
  return v;
}
