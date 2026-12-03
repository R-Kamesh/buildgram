import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const api = process.env.API_URL ?? "http://localhost:8090";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      "/api/v1/ws": { target: api.replace(/^http/, "ws"), ws: true },
      "/api": api,
      "/media": api,
    },
  },
  build: { sourcemap: false, chunkSizeWarningLimit: 600 },
});
