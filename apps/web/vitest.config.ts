import { vanillaExtractPlugin } from "@vanilla-extract/vite-plugin";
import { defineConfig } from "vitest/config";

export default defineConfig({
  // Не мержим vite.config.ts: там reactRouter() (не для Vitest) и tailwindcss() (в тестах не нужен).
  plugins: [vanillaExtractPlugin()],
  resolve: {
    tsconfigPaths: true,
  },
  test: {
    environment: "jsdom",
    environmentOptions: {
      jsdom: { url: "http://localhost:3000" },
    },
    setupFiles: ["./test/setup.ts"],
    include: ["app/**/*.{test,spec}.{ts,tsx}", "api/**/*.{test,spec}.{ts,tsx}", "test/**/*.{test,spec}.{ts,tsx}"],
    css: false,
    restoreMocks: true,
    clearMocks: true,
    coverage: {
      provider: "v8",
      reporter: ["text", "html", "json-summary"],
      include: ["app/**/*.{ts,tsx}", "api/**/*.ts"],
      exclude: [
        "app/entry.client.tsx",
        "app/entry.server.tsx",
        "app/routes.ts",
        "app/data/**",
        "app/styles/**",
        "app/components/icons/**",
        "**/*.d.ts",
        "**/*.test.{ts,tsx}",
      ],
    },
  },
});
