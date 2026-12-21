import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { themes } from "~/shared/styles/themes";

import { useTheme } from "../hooks/useTheme";
import { defaultCustomTheme } from "../model/theme";
import { ThemeProvider } from "./ThemeProvider";

vi.mock("~/shared/providers/AppProvider", () => ({
  useAppContext: () => ({ defaultTheme: "yuu" }),
}));

function Probe() {
  const { themeName, theme, setTheme, resetTheme, setCustomTheme, getCustomTheme } = useTheme();
  return (
    <div>
      <span data-testid="theme-name">{themeName}</span>
      <span data-testid="theme-bg">{theme.bg}</span>
      <span data-testid="stored-custom">{getCustomTheme()?.bg ?? "none"}</span>
      <button type="button" onClick={() => setTheme("wine")}>
        Wine
      </button>
      <button type="button" onClick={() => setTheme("custom")}>
        Custom
      </button>
      <button type="button" onClick={() => setTheme("missing")}>
        Missing
      </button>
      <button type="button" onClick={() => setCustomTheme({ ...defaultCustomTheme, bg: "#010203" })}>
        Save custom
      </button>
      <button type="button" onClick={resetTheme}>
        Reset
      </button>
    </div>
  );
}

describe("ThemeProvider", () => {
  it("applies known themes and falls back for unknown or missing custom themes", async () => {
    const user = userEvent.setup();
    render(
      <ThemeProvider>
        <Probe />
      </ThemeProvider>,
    );

    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "yuu"));
    expect(screen.getByTestId("theme-bg")).toHaveTextContent(themes.yuu.bg);

    await user.click(screen.getByRole("button", { name: "Wine" }));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "wine"));
    expect(localStorage.getItem("theme")).toBe("wine");
    expect(screen.getByTestId("theme-bg")).toHaveTextContent(themes.wine.bg);

    await user.click(screen.getByRole("button", { name: "Custom" }));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "yuu"));
    expect(screen.getByTestId("theme-name")).toHaveTextContent("yuu");

    await user.click(screen.getByRole("button", { name: "Missing" }));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "yuu"));
    expect(localStorage.getItem("theme")).toBe("yuu");

    await user.click(screen.getByRole("button", { name: "Reset" }));
    expect(localStorage.getItem("theme")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Save custom" }));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "custom"));
    expect(screen.getByTestId("stored-custom")).toHaveTextContent("#010203");
    expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("#010203");
  });

  it("restores a stored custom theme when selecting custom", async () => {
    localStorage.setItem("custom-theme", JSON.stringify({ ...defaultCustomTheme, bg: "#111213" }));
    const user = userEvent.setup();
    render(
      <ThemeProvider>
        <Probe />
      </ThemeProvider>,
    );

    await screen.findByTestId("theme-name");
    expect(screen.getByTestId("stored-custom")).toHaveTextContent("#111213");

    await user.click(screen.getByRole("button", { name: "Wine" }));
    await user.click(screen.getByRole("button", { name: "Custom" }));

    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "custom"));
    expect(screen.getByTestId("theme-name")).toHaveTextContent("custom");
    expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("#111213");
  });
});
