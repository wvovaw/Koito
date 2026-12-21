import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

import { themes } from "~/shared/styles/themes";
import { themeKeys, themeVars } from "~/shared/styles/vars";

import {
  applyCustomThemeVars,
  clearCustomThemeVars,
  defaultCustomTheme,
  getStoredCustomTheme,
  parseCustomTheme,
  resolveInitialTheme,
  serializeCustomTheme,
} from "./theme";

describe("theme model", () => {
  it("serializes and parses custom theme JSON", () => {
    const serialized = serializeCustomTheme(defaultCustomTheme);

    expect(serialized).toContain('"bg": "#1e1816"');
    expect(parseCustomTheme(serialized)).toEqual(defaultCustomTheme);
    expect(parseCustomTheme("{invalid")).toBeUndefined();
    expect(parseCustomTheme("null")).toBeUndefined();
    expect(parseCustomTheme("{}")).toBeUndefined();
  });

  it("applies and clears every custom theme CSS variable", () => {
    const custom = { ...defaultCustomTheme, bg: "#010203", fg: "#fefefe" };
    applyCustomThemeVars(custom);

    for (const key of themeKeys) {
      expect(document.documentElement.style.getPropertyValue(themeVars[key])).toBe(custom[key]);
    }
    expect(new Set(themeKeys)).toEqual(new Set(Object.keys(themeVars)));
    expect(new Set(themeKeys)).toEqual(new Set(Object.keys(defaultCustomTheme)));

    clearCustomThemeVars();

    for (const cssVar of Object.values(themeVars)) {
      expect(document.documentElement.style.getPropertyValue(cssVar)).toBe("");
    }
  });

  it("keeps theme CSS in sync with theme data", () => {
    const themesCss = readFileSync("app/shared/styles/themes.css", "utf8");
    for (const [name, theme] of Object.entries(themes)) {
      const block = new RegExp(`\\[data-theme="${name}"\\]\\s*\\{([^}]*)\\}`).exec(themesCss)?.[1];
      expect(block, name).toBeDefined();
      for (const key of themeKeys) {
        expect(block).toContain(`${themeVars[key]}: ${theme[key].toLowerCase()};`);
      }
    }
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
