import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  // A font or picture stays a file of its own: the pages allow no data: font (their CSP).
  build: { assetsInlineLimit: 0 },
  server: { host: "127.0.0.1", port: 5173, strictPort: true },
  test: { environment: "jsdom" },
});
