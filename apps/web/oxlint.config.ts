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

    // Tech debt
    "react/exhaustive-effect-dependencies": "warn",
    "react-hooks/exhaustive-deps": "warn",
    "react/set-state-in-effect": "warn",
    "react/purity": "warn",
    "react/no-array-index-key": "warn",
    "react/jsx-no-constructed-context-values": "warn",
    "react/memo-dependencies": "warn",
    "react/refs": "warn",
  },
  ignorePatterns: ["build", ".react-router", "node_modules", "public", "app/shared/api/generated"],
});
