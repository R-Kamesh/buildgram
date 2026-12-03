import type { UserMini } from "../lib/types";
import { BlurImage } from "./BlurImage";

const tones = ["#2E44D9", "#E8446A", "#1F8A5B", "#C2410C", "#7C3AED", "#0E7490"];

export function Avatar({ user, size = 36, ring = false }: { user: UserMini; size?: number; ring?: boolean }) {
  const style = { width: size, height: size };
  const cls = `inline-block shrink-0 rounded-full align-middle ${ring ? "ring-2 ring-panel outline-2 outline-line" : ""}`;
  if (user.avatarUrl) {
    return (
      <span className={cls} style={style}>
        <BlurImage src={user.avatarUrl} blurhash={user.avatarBlurhash} alt="" eager className="h-full w-full rounded-full" />
      </span>
    );
  }
  const bg = tones[user.id % tones.length];
  return (
    <span
      className={`${cls} !grid place-items-center font-display font-semibold text-white`}
      style={{ ...style, background: bg, fontSize: size * 0.42 }}
      aria-hidden
    >
      {(user.displayName || user.username).slice(0, 1).toUpperCase()}
    </span>
  );
}
