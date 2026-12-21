import { describe, expect, it } from "vitest";

import { themes } from "~/shared/styles/themes.css";

import {
  applyCustomThemeVars,
  clearCustomThemeVars,
  defaultCustomTheme,
  getStoredCustomTheme,
  parseCustomTheme,
  resolveInitialTheme,
  serializeCustomTheme,
  toKebabCase,
} from "./theme";

describe("theme model", () => {
  it("serializes and parses custom theme JSON", () => {
    const serialized = serializeCustomTheme(defaultCustomTheme);

    expect(serialized).toContain('"bg": "#1e1816"');
    expect(parseCustomTheme(serialized)).toEqual(defaultCustomTheme);
    expect(parseCustomTheme("{invalid")).toBeUndefined();
    expect(parseCustomTheme("null")).toBeUndefined();
  });

  it("converts camelCase keys and applies/clears custom theme CSS variables", () => {
    expect(toKebabCase("bgSecondary")).toBe("bg-secondary");

    applyCustomThemeVars({ ...defaultCustomTheme, bg: "#010203", fg: "#fefefe" });

    expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("#010203");
    expect(document.documentElement.style.getPropertyValue("--color-fg")).toBe("#fefefe");

    clearCustomThemeVars();

    expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("");
    expect(document.documentElement.style.getPropertyValue("--color-fg")).toBe("");
  });

  it("reads stored custom themes and strips the name field", () => {
    expect(getStoredCustomTheme()).toBeUndefined();

    localStorage.setItem("custom-theme", JSON.stringify({ ...defaultCustomTheme, name: "custom", bg: "#111111" }));
    expect(getStoredCustomTheme()).toMatchObject({ bg: "#111111" });
    expect(getStoredCustomTheme()).not.toHaveProperty("name");

    localStorage.setItem("custom-theme", "{invalid");
    expect(getStoredCustomTheme()).toBeUndefined();
  });

  it("resolves the initial theme from storage, custom theme, and configured default", () => {
    expect(resolveInitialTheme("yuu", "wine")).toEqual({ themeName: "wine", theme: themes.wine });
    expect(resolveInitialTheme("yuu", null)).toEqual({ themeName: "yuu", theme: themes.yuu });
    expect(resolveInitialTheme("yuu", "unknown")).toEqual({ themeName: "yuu", theme: themes.yuu });

    localStorage.setItem("custom-theme", JSON.stringify({ ...defaultCustomTheme, bg: "#111111" }));
    expect(resolveInitialTheme("yuu", "custom")).toEqual({
      themeName: "custom",
      theme: expect.objectContaining({ bg: "#111111" }),
    });

    localStorage.removeItem("custom-theme");
    expect(resolveInitialTheme("yuu", "custom")).toEqual({ themeName: "yuu", theme: themes.yuu });
  });
});
