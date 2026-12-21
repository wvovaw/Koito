import { type Theme, themes } from "~/shared/styles/themes";
import { themeKeys, themeVars } from "~/shared/styles/vars";

export const defaultCustomTheme: Theme = {
  bg: "#1e1816",
  bgSecondary: "#2f2623",
  bgTertiary: "#453733",
  fg: "#f8f3ec",
  fgSecondary: "#d6ccc2",
  fgTertiary: "#b4a89c",
  primary: "#f5a97f",
  primaryDim: "#d88b65",
  accent: "#f9db6d",
  accentDim: "#d9bc55",
  error: "#e26c6a",
  warning: "#f5b851",
  success: "#8fc48f",
  info: "#87b8dd",
};

export function serializeCustomTheme(theme: Theme): string {
  return JSON.stringify(theme, null, "  ");
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function isTheme(value: unknown): value is Theme {
  return isRecord(value) && themeKeys.every((key) => typeof value[key] === "string");
}

export function parseCustomTheme(value: string): Theme | undefined {
  try {
    const parsed: unknown = JSON.parse(value);
    return isTheme(parsed) ? parsed : undefined;
  } catch {
    return undefined;
  }
}

export function applyCustomThemeVars(theme: Theme) {
  const root = document.documentElement;
  for (const key of themeKeys) {
    const value = theme[key];
    if (value) root.style.setProperty(themeVars[key], value);
  }
}

export function clearCustomThemeVars() {
  for (const cssVar of Object.values(themeVars)) {
    document.documentElement.style.removeProperty(cssVar);
  }
}

export function getStoredCustomTheme(): Theme | undefined {
  const themeStr = localStorage.getItem("custom-theme");
  if (!themeStr) return undefined;
  try {
    const parsed: unknown = JSON.parse(themeStr);
    if (!isRecord(parsed)) return undefined;
    const { name: _name, ...theme } = parsed;
    return isTheme(theme) ? theme : undefined;
  } catch {
    return undefined;
  }
}

export function resolveInitialTheme(defaultTheme: string, storedTheme: string | null) {
  const initialTheme = storedTheme ?? defaultTheme;
  if (initialTheme === "custom") {
    const customTheme = getStoredCustomTheme();
    if (customTheme) return { themeName: "custom", theme: customTheme };
    return { themeName: defaultTheme, theme: themes[defaultTheme] };
  }
  const theme = themes[initialTheme];
  if (theme) return { themeName: initialTheme, theme };
  return { themeName: defaultTheme, theme: themes[defaultTheme] };
}
