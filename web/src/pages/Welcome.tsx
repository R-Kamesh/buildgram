import { useQuery } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link, Navigate, useNavigate } from "react-router";
import { BlurImage } from "../components/BlurImage";
import { Logo } from "../components/Shell";
import { api, errorMessage } from "../lib/api";
import { useAuth } from "../lib/auth";
import { DEMO, REPO_URL } from "../lib/config";
import type { Page, Post } from "../lib/types";

export function Welcome({ mode }: { mode: "login" | "register" }) {
  const { user, signIn, register } = useAuth();
  const nav = useNavigate();
  const [busy, setBusy] = useState<"form" | "demo" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [f, setF] = useState({ login: "", username: "", email: "", password: "", displayName: "" });
  const posts = useQuery({ queryKey: ["explore-mosaic"], queryFn: () => api<Page<Post>>("/explore?limit=18") });

  if (user) return <Navigate to="/" replace />;

  const run = async (kind: "form" | "demo", fn: () => Promise<void>) => {
    setBusy(kind);
    setError(null);
    try {
      await fn();
      nav("/", { replace: true });
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(null);
    }
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    run("form", () => (mode === "login" ? signIn(f.login, f.password) : register(f)));
  };
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: e.target.value });
  const mosaic = posts.data?.items ?? [];

  return (
    <div className="grid min-h-dvh lg:grid-cols-[1.15fr_1fr]">
      {/* A wall of what people are actually posting right now. */}
      <section aria-label="Recent posts" className="relative hidden overflow-hidden bg-ink lg:block">
        <div className="absolute inset-[-4%] grid rotate-[-4deg] grid-cols-3 gap-3 p-3">
          {(mosaic.length ? mosaic : Array.from({ length: 18 }, () => null)).map((p, i) => (
            <div key={p?.id ?? i} className={`overflow-hidden rounded-2xl ${i % 3 === 1 ? "translate-y-[18%]" : ""}`}>
              {p ? (
                <BlurImage src={p.media.urls!.md} blurhash={p.media.blurhash} alt="" eager className="aspect-[4/5] w-full" />
              ) : (
                <div className="aspect-[4/5] w-full bg-white/5" />
              )}
            </div>
          ))}
        </div>
        <div className="absolute inset-0 bg-gradient-to-t from-ink/85 via-ink/10 to-transparent" />
        <div className="absolute inset-x-0 bottom-0 p-12 text-white">
          <p className="max-w-[17ch] font-display text-[54px] leading-[0.98] font-semibold tracking-[-0.035em]">
            Pictures worth a second look.
          </p>
          <p className="mt-4 max-w-[46ch] text-[16px] text-white/75">
            Share images, follow the people who make them, and watch likes and comments arrive as they happen.
          </p>
        </div>
      </section>

      <section className="flex flex-col px-6 py-10 sm:px-12">
        <Link to="/explore" className="flex items-center gap-2.5 self-start">
          <Logo size={34} />
          <span className="wordmark text-[30px] leading-none">buildgram</span>
        </Link>

        <div className="my-auto w-full max-w-[380px] self-center py-12">
          <h1 className="font-display text-[34px] leading-tight font-semibold tracking-[-0.025em]">
            {mode === "login" ? "Welcome back" : "Create your account"}
          </h1>
          <p className="mt-1.5 text-ink-2">
            {mode === "login" ? "Sign in to see your feed." : "It takes ten seconds. No email confirmation."}
          </p>

          <button
            type="button"
            onClick={() => run("demo", () => signIn(DEMO.login, DEMO.password))}
            disabled={!!busy}
            className="mt-7 flex h-12 w-full items-center justify-center gap-2 rounded-xl border border-line bg-panel font-semibold transition-colors hover:border-cobalt hover:text-cobalt disabled:opacity-60"
          >
            {busy === "demo" ? "Signing in…" : "Try the demo account"}
          </button>
          <div className="my-6 flex items-center gap-3 text-[13px] text-ink-3">
            <span className="h-px flex-1 bg-line" />
            or with your own
            <span className="h-px flex-1 bg-line" />
          </div>

          <form onSubmit={submit} className="space-y-3.5" noValidate>
            {mode === "login" ? (
              <Field label="Username or email" value={f.login} onChange={set("login")} autoComplete="username" autoFocus />
            ) : (
              <>
                <Field label="Username" value={f.username} onChange={set("username")} autoComplete="username" hint="Letters, numbers, dots and underscores." />
                <Field label="Name" value={f.displayName} onChange={set("displayName")} autoComplete="name" hint="Optional. Shown on your profile." />
                <Field label="Email" type="email" value={f.email} onChange={set("email")} autoComplete="email" />
              </>
            )}
            <Field
              label="Password"
              type="password"
              value={f.password}
              onChange={set("password")}
              autoComplete={mode === "login" ? "current-password" : "new-password"}
              hint={mode === "register" ? "At least 8 characters." : undefined}
            />
            {error && (
              <p role="alert" className="rounded-xl bg-rose/10 px-3.5 py-2.5 text-[14px] text-rose">
                {error}
              </p>
            )}
            <button
              disabled={!!busy}
              className="h-12 w-full rounded-xl bg-cobalt font-semibold text-white transition-colors hover:bg-cobalt-2 disabled:opacity-60"
            >
              {busy === "form" ? (mode === "login" ? "Signing in…" : "Creating account…") : mode === "login" ? "Sign in" : "Create account"}
            </button>
          </form>
          <p className="mt-6 text-center text-[14px] text-ink-2">
            {mode === "login" ? "New here? " : "Already have an account? "}
            <Link to={mode === "login" ? "/register" : "/login"} className="font-semibold text-cobalt hover:underline">
              {mode === "login" ? "Create an account" : "Sign in"}
            </Link>
          </p>
        </div>

        <p className="self-center text-center text-[13px] text-ink-3">
          Built with Go, PostgreSQL, Redis and React.{" "}
          <a href={REPO_URL} className="underline hover:text-ink" target="_blank" rel="noreferrer">
            Read the source
          </a>
        </p>
      </section>
    </div>
  );
}

function Field({ label, hint, ...p }: { label: string; hint?: string } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className="block">
      <span className="mb-1.5 block text-[13.5px] font-medium text-ink-2">{label}</span>
      <input
        {...p}
        className="h-12 w-full rounded-xl border border-line bg-panel px-3.5 text-[15px] transition-colors outline-none placeholder:text-ink-3 focus:border-cobalt focus:ring-4 focus:ring-cobalt/10"
      />
      {hint && <span className="mt-1 block text-[12.5px] text-ink-3">{hint}</span>}
    </label>
  );
}
