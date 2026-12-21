import { createContext, useEffect, useState, useCallback, type ReactNode } from "react";

import { useAppContext } from "~/shared/providers/AppProvider";
import { type Theme, themes } from "~/shared/styles/themes.css";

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

  const setTheme = (newThemeName: string) => {
    setThemeName(newThemeName);
    if (newThemeName === "custom") {
      const customTheme = getStoredCustomTheme();
      if (customTheme) {
        setCurrentTheme(customTheme);
      } else {
        // Fallback to default theme if no custom theme found
        setThemeName(defaultTheme);
        setCurrentTheme(themes[defaultTheme]);
      }
    } else {
      const foundTheme = themes[newThemeName];
      if (foundTheme) {
        localStorage.setItem("theme", newThemeName);
        setCurrentTheme(foundTheme);
      } else {
        setTheme(defaultTheme);
      }
    }
  };

  const resetTheme = () => {
    setThemeName(defaultTheme);
    localStorage.removeItem("theme");
    setCurrentTheme(themes[defaultTheme]);
  };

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

  return (
    <ThemeContext.Provider
      value={{
        themeName,
        theme: currentTheme,
        setTheme,
        resetTheme,
        setCustomTheme,
        getCustomTheme: getStoredCustomTheme,
      }}
    >
      {children}
    </ThemeContext.Provider>
  );
}

export { ThemeContext };
