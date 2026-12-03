import { getToken } from "./api";

type Listener = (type: string, data: unknown) => void;
const listeners = new Set<Listener>();
let ws: WebSocket | null = null;
let retry = 0;
let wanted = false;

export function onLive(fn: Listener) {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}

// connectLive keeps one socket open while signed in, reconnecting with backoff.
export function connectLive() {
  wanted = true;
  if (ws) return;
  const proto = location.protocol === "https:" ? "wss" : "ws";
  const sock = new WebSocket(`${proto}://${location.host}/api/v1/ws`);
  ws = sock;
  sock.onopen = () => {
    retry = 0;
    sock.send(JSON.stringify({ type: "auth", token: getToken() }));
  };
  sock.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data);
      listeners.forEach((l) => l(msg.type, msg.data));
    } catch {
      /* ignore */
    }
  };
  sock.onclose = () => {
    if (ws !== sock) return; // a socket we already replaced or closed on purpose
    ws = null;
    if (!wanted) return;
    const delay = Math.min(30_000, 1000 * 2 ** retry++) + Math.random() * 500;
    setTimeout(() => wanted && connectLive(), delay);
  };
}

export function disconnectLive() {
  wanted = false;
  const old = ws;
  ws = null;
  old?.close();
}
