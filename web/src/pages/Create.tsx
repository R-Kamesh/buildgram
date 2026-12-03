import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type DragEvent } from "react";
import { useNavigate } from "react-router";
import { ImageIcon } from "../components/Icons";
import { useToast } from "../components/Toasts";
import { api } from "../lib/api";
import type { Post } from "../lib/types";
import { useUpload } from "../lib/upload";

export function Create() {
  const nav = useNavigate();
  const qc = useQueryClient();
  const toast = useToast();
  const up = useUpload();
  const input = useRef<HTMLInputElement>(null);
  const [preview, setPreview] = useState<string | null>(null);
  const [caption, setCaption] = useState("");
  const [drag, setDrag] = useState(false);
  // One key per draft: a retried "Share" can never create two posts.
  const [key, setKey] = useState(() => crypto.randomUUID());

  useEffect(() => () => void (preview && URL.revokeObjectURL(preview)), [preview]);

  const pick = (f?: File) => {
    if (!f) return;
    if (!f.type.startsWith("image/")) return toast("Choose an image file.", "error");
    setPreview(URL.createObjectURL(f));
    setKey(crypto.randomUUID());
    void up.upload(f);
  };
  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    setDrag(false);
    pick(e.dataTransfer.files[0]);
  };

  const share = useMutation({
    mutationFn: () => api<Post>("/posts", { body: { mediaId: up.mediaId, caption }, headers: { "Idempotency-Key": key } }),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["feed"] });
      qc.invalidateQueries({ queryKey: ["user-posts"] });
      qc.invalidateQueries({ queryKey: ["me"] });
      toast("Shared", "ok");
      nav(`/p/${p.id}`);
    },
    onError: (e) => toast(e.message, "error"),
  });

  const status = up.error
    ? up.error
    : up.uploading
      ? "Uploading…"
      : up.processing
        ? "Preparing sizes…"
        : up.ready
          ? "Ready to share"
          : null;

  return (
    <div className="mx-auto max-w-[920px] px-4 py-6 md:px-6 md:py-10">
      <h1 className="mb-6 font-display text-[30px] font-semibold tracking-[-0.025em]">New post</h1>
      <div className="grid gap-6 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]">
        <div
          onDragOver={(e) => {
            e.preventDefault();
            setDrag(true);
          }}
          onDragLeave={() => setDrag(false)}
          onDrop={onDrop}
          className={`relative grid aspect-square place-items-center overflow-hidden rounded-2xl border-2 border-dashed transition-colors ${
            drag ? "border-cobalt bg-cobalt-soft" : preview ? "border-transparent bg-ink" : "border-line bg-panel"
          }`}
        >
          {preview ? (
            <>
              <img src={preview} alt="Preview of your image" className={`h-full w-full object-contain transition-[filter] duration-700 ${up.ready ? "" : "blur-[2px] saturate-50"}`} />
              <button
                onClick={() => input.current?.click()}
                className="absolute right-3 bottom-3 rounded-full bg-panel/95 px-4 py-2 text-[13.5px] font-semibold shadow hover:bg-panel"
              >
                Change image
              </button>
            </>
          ) : (
            <button onClick={() => input.current?.click()} className="flex flex-col items-center gap-3 p-8 text-center">
              <span className="grid h-16 w-16 place-items-center rounded-2xl bg-cobalt-soft text-cobalt">
                <ImageIcon width={30} height={30} />
              </span>
              <span className="font-semibold">Drop an image here, or choose one</span>
              <span className="text-[13.5px] text-ink-3">JPEG, PNG, GIF or WebP, up to 8 MB</span>
            </button>
          )}
          <input ref={input} type="file" accept="image/jpeg,image/png,image/gif,image/webp" className="hidden" onChange={(e) => pick(e.target.files?.[0])} />
        </div>

        <div className="flex flex-col">
          <label htmlFor="caption" className="mb-1.5 text-[14px] font-medium text-ink-2">
            Caption
          </label>
          <textarea
            id="caption"
            value={caption}
            onChange={(e) => setCaption(e.target.value)}
            maxLength={2200}
            rows={6}
            placeholder="Say something about it. Add #tags so people can find it."
            className="w-full resize-none rounded-xl border border-line bg-panel p-3.5 text-[15px] outline-none focus:border-cobalt focus:ring-4 focus:ring-cobalt/10"
          />
          <p className="mt-1 text-right text-[12.5px] text-ink-3">{caption.length} / 2,200</p>

          {status && (
            <p role="status" className={`mt-4 flex items-center gap-2 text-[14px] ${up.error ? "text-rose" : up.ready ? "text-ok" : "text-ink-2"}`}>
              {!up.error && !up.ready && <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent motion-reduce:animate-none" />}
              {status}
            </p>
          )}

          <button
            onClick={() => share.mutate()}
            disabled={!up.ready || share.isPending}
            className="mt-6 h-12 rounded-xl bg-cobalt font-semibold text-white transition-colors hover:bg-cobalt-2 disabled:cursor-not-allowed disabled:opacity-45 md:mt-auto"
          >
            {share.isPending ? "Sharing…" : "Share"}
          </button>
        </div>
      </div>
    </div>
  );
}
