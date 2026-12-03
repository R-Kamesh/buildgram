import { useQuery } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { api } from "./api";
import type { MediaView } from "./types";

// useUpload sends a file and then follows its processing until ready (socket push, with polling as backup).
export function useUpload() {
  const [mediaId, setMediaId] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const status = useQuery({
    queryKey: ["media", mediaId],
    queryFn: () => api<MediaView>(`/media/${mediaId}`),
    enabled: !!mediaId,
    refetchInterval: (q) => (q.state.data?.status === "processing" || !q.state.data ? 900 : false),
  });

  const upload = useCallback(async (file: File) => {
    setError(null);
    setMediaId(null);
    if (file.size > 8 * 1024 * 1024) {
      setError("Images can be at most 8 MB.");
      return;
    }
    setUploading(true);
    try {
      const form = new FormData();
      form.append("file", file);
      const m = await api<MediaView>("/media", { form });
      setMediaId(m.id);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Upload failed. Try again.");
    } finally {
      setUploading(false);
    }
  }, []);

  const reset = useCallback(() => {
    setMediaId(null);
    setError(null);
  }, []);

  const media = status.data;
  return {
    upload,
    reset,
    mediaId,
    media,
    uploading,
    processing: !!mediaId && (!media || media.status === "processing"),
    ready: media?.status === "ready",
    error: error ?? (media?.status === "failed" ? media.error || "That image could not be processed. Try another." : null),
  };
}
