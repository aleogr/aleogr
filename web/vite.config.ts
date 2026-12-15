/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In development the screen runs on its own port and sends /api to the service.
export default defineConfig({
  plugins: [react()],
  server: { proxy: { "/api": "http://localhost:8080" } },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test-setup.ts"],
    // This library has imports without file extensions; the bundler resolves them.
    server: { deps: { inline: ["@material/material-color-utilities"] } },
  },
});
