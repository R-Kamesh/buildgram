import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { Avatar } from "../components/Avatar";
import { useToast } from "../components/Toasts";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import type { UserView } from "../lib/types";
import { useUpload } from "../lib/upload";

export function EditProfile() {
  const { user, setUser } = useAuth();
  const nav = useNavigate();
  const qc = useQueryClient();
  const toast = useToast();
  const up = useUpload();
  const file = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(user?.displayName ?? "");
  const [bio, setBio] = useState(user?.bio ?? "");
  const [preview, setPreview] = useState<string | null>(null);
  useEffect(() => () => void (preview && URL.revokeObjectURL(preview)), [preview]);

  const save = useMutation({
    mutationFn: () =>
      api<UserView>("/me", {
        method: "PATCH",
        body: { displayName: name, bio, ...(up.ready ? { avatarMediaId: up.mediaId } : {}) },
      }),
    onSuccess: (u) => {
      setUser(u);
      qc.setQueryData(["user", u.username.toLowerCase()], u);
      toast("Profile saved", "ok");
      nav(`/${u.username}`);
    },
    onError: (e) => toast(e.message, "error"),
  });
  if (!user) return null;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const busy = up.uploading || up.processing;

  return (
    <form onSubmit={submit} className="mx-auto max-w-[560px] px-4 py-6 md:px-6 md:py-10">
      <h1 className="mb-6 font-display text-[36px] leading-none font-semibold tracking-[-0.04em] md:mb-8 md:text-[44px]">Edit profile</h1>
      <div className="flex items-center gap-5 rounded-[20px] border border-white/[.08] bg-white/[.03] p-4">
        {preview ? <img src={preview} alt="" className="h-16 w-16 rounded-full object-cover" /> : <Avatar user={user} size={64} />}
        <div>
          <p className="font-semibold">@{user.username}</p>
          <button type="button" onClick={() => file.current?.click()} className="rounded text-[14px] font-semibold text-cobalt hover:underline disabled:opacity-50" disabled={busy}>
            {busy ? "Uploading photo…" : "Change photo"}
          </button>
          {up.error && <p className="text-[13px] text-rose">{up.error}</p>}
        </div>
        <input
          ref={file}
          type="file"
          accept="image/*"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (!f) return;
            setPreview(URL.createObjectURL(f));
            void up.upload(f);
          }}
        />
      </div>
      <label className="mt-6 block">
        <span className="mb-1.5 block text-[14px] font-medium text-ink-2">Name</span>
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={50}
          className="field h-12 px-3.5"
        />
      </label>
      <label className="mt-4 block">
        <span className="mb-1.5 block text-[14px] font-medium text-ink-2">Bio</span>
        <textarea
          value={bio}
          onChange={(e) => setBio(e.target.value)}
          maxLength={160}
          rows={3}
          className="field resize-none p-3.5 leading-[1.55]"
        />
        <span className="block text-right text-[12.5px] text-ink-3">{bio.length} / 160</span>
      </label>
      <div className="mt-6 flex justify-end gap-2">
        <button type="button" onClick={() => nav(-1)} className="h-11 rounded-full px-5 font-medium text-ink-2 transition-colors duration-200 hover:bg-white/[.06] hover:text-ink">
          Cancel
        </button>
        <button disabled={save.isPending || busy || !name.trim()} className="btn-primary h-11 rounded-full px-6">
          {save.isPending ? "Saving…" : "Save profile"}
        </button>
      </div>
    </form>
  );
}
