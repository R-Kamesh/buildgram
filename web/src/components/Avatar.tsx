import type { UserMini } from "../lib/types";
import { BlurImage } from "./BlurImage";

const tones = ["#AAB5FF", "#FF8FA6", "#7FDDB0", "#FFB37A", "#C9A8FF", "#7CD3E6"];

export function Avatar({ user, size = 36, ring = false }: { user: UserMini; size?: number; ring?: boolean }) {
  const style = { width: size, height: size };
  const cls = `inline-block shrink-0 rounded-full align-middle ${ring ? "ring-2 ring-paper outline-2 outline-white/15" : ""}`;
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
      className={`${cls} !grid place-items-center font-display font-semibold text-void`}
      style={{ ...style, background: bg, fontSize: size * 0.42 }}
      aria-hidden
    >
      {(user.displayName || user.username).slice(0, 1).toUpperCase()}
    </span>
  );
}
