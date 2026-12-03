import { useEffect, useRef, type ReactNode } from "react";
import { CloseIcon } from "./Icons";

// Sheet is a modal dialog: a bottom sheet on phones, a centred panel on larger screens.
export function Sheet({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current!;
    d.showModal();
    return () => d.close();
  }, []);
  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && onClose()}
      className="sheet-in m-0 mt-auto max-h-[80dvh] w-full max-w-none rounded-t-3xl border border-white/10 bg-panel p-0 text-ink backdrop:bg-black/60 backdrop:backdrop-blur-sm md:m-auto md:max-w-[420px] md:rounded-3xl"
      aria-label={title}
    >
      <div className="flex items-center border-b border-white/[.07] px-5 py-3.5">
        <h2 className="font-display text-[18px] font-semibold">{title}</h2>
        <button onClick={onClose} className="-mr-2 ml-auto grid h-9 w-9 place-items-center rounded-full hover:bg-white/[.08]" aria-label="Close">
          <CloseIcon width={20} height={20} />
        </button>
      </div>
      <div className="max-h-[calc(80dvh-60px)] overflow-y-auto">{children}</div>
    </dialog>
  );
}
