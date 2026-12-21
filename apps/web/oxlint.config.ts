import { defineConfig } from "oxlint";

export default defineConfig({
  plugins: ["react", "typescript", "unicorn", "oxc"],
  jsPlugins: ["./oxlint-plugin-no-comments.mjs"],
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
    "koito/no-comments": "error",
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
    "no-restricted-globals": [
      "error",
      {
        globals: [
          {
            name: "fetch",
            message: "Use the shared API client (shared/api/client.ts) or feature API operations instead of raw fetch.",
          },
        ],
        checkGlobalObject: true,
      },
    ],
    "no-restricted-properties": [
      "error",
      {
        object: "globalThis",
        property: "console",
        message: "Use shared/lib/logger.ts instead of console directly.",
      },
      {
        object: "window",
        property: "console",
        message: "Use shared/lib/logger.ts instead of console directly.",
      },
      {
        object: "self",
        property: "console",
        message: "Use shared/lib/logger.ts instead of console directly.",
      },
    ],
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
      files: ["app/shared/lib/logger.ts"],
      rules: {
        "no-console": "off",
      },
    },
    {
      files: ["app/shared/api/client.ts", "**/*.test.{ts,tsx}", "**/*.spec.{ts,tsx}", "test/**/*.{ts,tsx}"],
      rules: {
        "no-restricted-globals": "off",
      },
    },
  ],
  ignorePatterns: ["build", ".react-router", "node_modules", "public", "app/shared/api/generated"],
});
