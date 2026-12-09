import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  define: { __BUILD_TIME__: JSON.stringify(new Date().toISOString()) },
  build: { outDir: "../backend/web/dist", emptyOutDir: true },
  server: {
    proxy: Object.fromEntries(
      ["/api", "/docs", "/openapi.yaml"].map((path) => [
        path,
        {
          target: process.env.API_PROXY_TARGET || "http://127.0.0.1:3000",
          changeOrigin: false,
        },
      ]),
    ),
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{js,jsx}"],
    restoreMocks: true,
  },
});
