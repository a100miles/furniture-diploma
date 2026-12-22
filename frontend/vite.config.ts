/// <reference types="vitest" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/aula-api": { target: "http://127.0.0.1:8001", rewrite: (path: string) => path.replace(/^\/aula-api/, "") },
      "/api": process.env.VITE_API_PROXY ?? "http://localhost:8000",
    },
  },
  test: {
    environment: "node",
    // Messages are asserted in English, whatever the machine locale.
    setupFiles: ["app/i18n/english.setup.ts"],
  },
});
