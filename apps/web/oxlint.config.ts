import { defineConfig } from "oxlint";

export default defineConfig({
  plugins: ["react", "typescript", "unicorn", "oxc"],
  env: {
    browser: true,
    es2024: true,
  },
  categories: {
    correctness: "error",
    suspicious: "error",
    perf: "error",
  },
  rules: {
    "react/react-in-jsx-scope": "off",
    "react/exhaustive-effect-dependencies": "error",
    "react-hooks/exhaustive-deps": "error",
    "react/set-state-in-effect": "error",
    "react/purity": "error",
    "react/no-array-index-key": "error",
    "react/jsx-no-constructed-context-values": "error",
    "react/memo-dependencies": "error",
    "react/refs": "error",
    "typescript/no-explicit-any": "error",
    "no-console": "error",
  },
  overrides: [
    {
      files: ["app/shared/**/*.{ts,tsx}"],
      excludeFiles: ["**/*.test.{ts,tsx}", "**/*.spec.{ts,tsx}"],
      rules: {
        "no-restricted-imports": [
          "error",
          {
            patterns: [
              {
                regex: "^~/(features|routes)(/|$)",
                message: "shared must not import features or routes; compose them above shared",
              },
              {
                regex: "^(?:\\.\\./)+(features|routes)(/|$)",
                message: "shared must not import features or routes; compose them above shared",
              },
            ],
          },
        ],
      },
    },
    {
      files: ["app/features/**/*.{ts,tsx}"],
      excludeFiles: ["**/*.test.{ts,tsx}", "**/*.spec.{ts,tsx}"],
      rules: {
        "no-restricted-imports": [
          "error",
          {
            patterns: [
              {
                regex: "^~/(routes)(/|$)",
                message: "features must not import routes",
              },
              {
                regex: "^(?:\\.\\./)+(routes)(/|$)",
                message: "features must not import routes",
              },
              {
                regex: "^~/features/[^/]+/",
                message: "import other features through their public index.ts",
              },
            ],
          },
        ],
      },
    },
    {
      files: ["app/routes/**/*.{ts,tsx}"],
      excludeFiles: ["**/*.test.{ts,tsx}", "**/*.spec.{ts,tsx}"],
      rules: {
        "no-restricted-imports": [
          "error",
          {
            patterns: [
              {
                regex: "^~/features/[^/]+/",
                message: "routes must import features through their public index.ts",
              },
              {
                regex: "^~/(routes)(/|$)",
                message: "routes must not import other routes",
              },
              {
                regex: "^(?:\\.\\./)+(routes)(/|$)",
                message: "routes must not import other routes",
              },
              {
                regex: "^~/shared/api(/|$)",
                message: "routes are composition-only; access API through features",
              },
            ],
          },
        ],
      },
    },
    {
      files: ["app/entry.server.tsx"],
      rules: {
        "no-console": ["error", { allow: ["error"] }],
      },
    },
  ],
  ignorePatterns: ["build", ".react-router", "node_modules", "public", "app/shared/api/generated"],
});
