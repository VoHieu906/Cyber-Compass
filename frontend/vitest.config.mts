import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    css: false,
    // One worker per physical core. Vitest's default (logical cores minus one) made the slowest jsdom tests
    // reach the 5 s limit under load; 8 workers keep every test under about 3 s for a few seconds more in total.
    maxWorkers: 8,
  },
});
