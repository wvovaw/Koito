import { createContext, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";

import { useAppContext } from "~/shared/providers/AppProvider";
import { type Theme, themes } from "~/shared/styles/themes";

import { applyCustomThemeVars, clearCustomThemeVars, getStoredCustomTheme, resolveInitialTheme } from "../model/theme";

interface ThemeContextValue {
  themeName: string;
  theme: Theme;
  setTheme: (theme: string) => void;
  resetTheme: () => void;
  setCustomTheme: (theme: Theme) => void;
  getCustomTheme: () => Theme | undefined;
}

const ThemeContext = createContext<ThemeContextValue | undefined>(undefined);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const { defaultTheme } = useAppContext();
  const [initial] = useState(() => resolveInitialTheme(defaultTheme, localStorage.getItem("theme")));
  const [themeName, setThemeName] = useState(initial.themeName);
  const [currentTheme, setCurrentTheme] = useState<Theme>(initial.theme);

  const setTheme = useCallback(
    (newThemeName: string) => {
      if (newThemeName === "custom") {
        const customTheme = getStoredCustomTheme();
        if (customTheme) {
          setThemeName("custom");
          setCurrentTheme(customTheme);
        } else {
          setThemeName(defaultTheme);
          setCurrentTheme(themes[defaultTheme]);
        }
        return;
      }
      const foundTheme = themes[newThemeName];
      if (foundTheme) {
        localStorage.setItem("theme", newThemeName);
        setThemeName(newThemeName);
        setCurrentTheme(foundTheme);
      } else {
        setThemeName(defaultTheme);
        localStorage.setItem("theme", defaultTheme);
        setCurrentTheme(themes[defaultTheme]);
      }
    },
    [defaultTheme],
  );

  const resetTheme = useCallback(() => {
    setThemeName(defaultTheme);
    localStorage.removeItem("theme");
    setCurrentTheme(themes[defaultTheme]);
  }, [defaultTheme]);

  const setCustomTheme = useCallback((customTheme: Theme) => {
    localStorage.setItem("custom-theme", JSON.stringify(customTheme));
    applyCustomThemeVars(customTheme);
    setThemeName("custom");
    localStorage.setItem("theme", "custom");
    setCurrentTheme(customTheme);
  }, []);

  useEffect(() => {
    const root = document.documentElement;

    root.setAttribute("data-theme", themeName);
    //custom themes aren't in themes, so use the applied theme
    localStorage.setItem("bgcolor", currentTheme.bg);

    if (themeName === "custom") {
      applyCustomThemeVars(currentTheme);
    } else {
      clearCustomThemeVars();
    }
  }, [themeName, currentTheme]);

  const contextValue = useMemo(
    () => ({
      themeName,
      theme: currentTheme,
      setTheme,
      resetTheme,
      setCustomTheme,
      getCustomTheme: getStoredCustomTheme,
    }),
    [themeName, currentTheme, setTheme, resetTheme, setCustomTheme],
  );

  return <ThemeContext.Provider value={contextValue}>{children}</ThemeContext.Provider>;
}

export { ThemeContext };
