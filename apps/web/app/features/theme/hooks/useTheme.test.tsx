import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { themes } from "~/shared/styles/themes";

import { ThemeContext } from "../providers/ThemeProvider";
import { useTheme } from "./useTheme";

const contextValue = {
  themeName: "yuu",
  theme: themes.yuu,
  setTheme: () => {},
  resetTheme: () => {},
  setCustomTheme: () => {},
  getCustomTheme: () => undefined,
};

describe("useTheme", () => {
  it("throws outside ThemeProvider", () => {
    expect(() => renderHook(() => useTheme())).toThrow("useTheme must be used within a ThemeProvider");
  });

  it("returns the context value from ThemeProvider", () => {
    const { result } = renderHook(() => useTheme(), {
      wrapper: ({ children }) => <ThemeContext.Provider value={contextValue}>{children}</ThemeContext.Provider>,
    });

    expect(result.current).toBe(contextValue);
  });
});
