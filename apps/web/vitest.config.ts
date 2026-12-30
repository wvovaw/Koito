import { defineConfig } from "vitest/config";

export default defineConfig({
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
      reportOnFailure: true,
      include: ["app/**/*.{ts,tsx}"],
      exclude: [
        "app/entry.client.tsx",
        "app/routes.ts",
        "app/data/**",
        "app/shared/styles/**",
        "app/components/icons/**",
        "app/routes/Prototype/**",
        "**/*.d.ts",
        "**/*.test.{ts,tsx}",
      ],
      thresholds: {
        statements: 96,
        branches: 89,
        functions: 94,
        lines: 97,
      },
    },
  },
});
