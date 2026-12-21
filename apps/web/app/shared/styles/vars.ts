import { themes, type Theme } from "./themes";

export const themeKeys = [
  "bg",
  "bgSecondary",
  "bgTertiary",
  "fg",
  "fgSecondary",
  "fgTertiary",
  "primary",
  "primaryDim",
  "accent",
  "accentDim",
  "error",
  "warning",
  "info",
  "success",
] as const satisfies readonly (keyof Theme)[];

export const themeVars = {
  bg: "--color-bg",
  bgSecondary: "--color-bg-secondary",
  bgTertiary: "--color-bg-tertiary",
  fg: "--color-fg",
  fgSecondary: "--color-fg-secondary",
  fgTertiary: "--color-fg-tertiary",
  primary: "--color-primary",
  primaryDim: "--color-primary-dim",
  accent: "--color-accent",
  accentDim: "--color-accent-dim",
  error: "--color-error",
  warning: "--color-warning",
  info: "--color-info",
  success: "--color-success",
} as const satisfies Record<(typeof themeKeys)[number], string>;

export const themesCss = Object.entries(themes)
  .map(
    ([name, theme]) =>
      `[data-theme="${name}"] {\n${themeKeys.map((key) => `  ${themeVars[key]}: ${theme[key]};`).join("\n")}\n}`,
  )
  .join("\n\n");
