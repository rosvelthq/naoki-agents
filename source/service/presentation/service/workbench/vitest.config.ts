import path from "node:path";
import { defineConfig } from "vitest/config";

// Standalone from vite.config.ts on purpose: unit tests cover pure logic and
// must not pull in the workbench PG dev plugin (which opens a DB connection).
export default defineConfig({
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "src"),
    },
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
