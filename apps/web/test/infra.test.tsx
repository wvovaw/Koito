import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { themes } from "~/shared/styles/themes.css";

import { configFixture } from "./mocks/fixtures";
import { renderWithProviders } from "./render";

function Counter() {
  return <button type="button">click me</button>;
}

describe("test infrastructure", () => {
  it("renders TSX with Testing Library and jest-dom", async () => {
    renderWithProviders(<Counter />);
    const button = screen.getByRole("button", { name: "click me" });
    expect(button).toBeInTheDocument();
    await userEvent.setup().click(button);
  });

  it("resolves vanilla-extract styles", () => {
    expect(themes.yuu).toBeDefined();
  });

  it("intercepts relative API requests with MSW", async () => {
    const response = await fetch("/apis/web/v1/config");
    await expect(response.json()).resolves.toEqual(configFixture);
  });
});
