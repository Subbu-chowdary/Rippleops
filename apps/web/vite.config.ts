import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const gateway = process.env.VITE_PROXY_TARGET || "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  envDir: ".",
  define: {
    "import.meta.env.VITE_API_BASE": JSON.stringify(process.env.VITE_API_BASE || ""),
    "import.meta.env.VITE_API_KEY": JSON.stringify(
      process.env.VITE_API_KEY || process.env.RIPPLEOPS_API_KEY || "rippleops-dev-key",
    ),
  },
  test: { include: ["src/**/*.test.ts"] },
  server: {
    host: true,
    port: 5173,
    proxy: {
      "/api": { target: gateway, changeOrigin: true, ws: true },
      "/v1": { target: gateway, changeOrigin: true },
      "/healthz": { target: gateway, changeOrigin: true },
    },
  },
});
