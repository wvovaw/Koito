import { defineConfig } from "vitest/config";

export default defineConfig({
  // Не мержим vite.config.ts: там reactRouter() и tailwindcss() (в тестах не нужны).
  resolve: {
    tsconfigPaths: true,
  },
  test: {
    environment: "jsdom",
    environmentOptions: {
      jsdom: { url: "http://localhost:3000" },
    },
    setupFiles: ["./test/setup.ts"],
    include: ["app/**/*.{test,spec}.{ts,tsx}", "test/**/*.{test,spec}.{ts,tsx}"],
    css: false,
    restoreMocks: true,
    clearMocks: true,
    coverage: {
      provider: "v8",
      reporter: ["text", "html", "json-summary"],
      include: ["app/**/*.{ts,tsx}"],
      exclude: [
        "app/entry.client.tsx",
        "app/entry.server.tsx",
        "app/routes.ts",
        "app/data/**",
        "app/shared/styles/**",
        "app/components/icons/**",
        "**/*.d.ts",
        "**/*.test.{ts,tsx}",
      ],
    },
  },
});
