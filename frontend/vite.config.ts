/// <reference types="vitest" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

/** The Go core answers everything and forwards what needs a model to the Python AI service. */
const core = process.env.VITE_API_PROXY || "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/aula-api": { target: core, rewrite: (path: string) => path.replace(/^\/aula-api/, "") },
      "/api": core,
    },
  },
  test: {
    environment: "node",
    // Messages are asserted in English, whatever the machine locale.
    setupFiles: ["app/i18n/english.setup.ts"],
  },
});
