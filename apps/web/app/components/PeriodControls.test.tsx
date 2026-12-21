import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, useLocation } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProvider } from "~/shared/providers/AppProvider";

import { server } from "../../test/mocks/server";
import { renderWithProviders } from "../../test/render";
import PeriodControls from "./PeriodControls";

function TestPage() {
  const location = useLocation();
  return (
    <>
      <PeriodControls defaultPeriod="day" />
      <output data-testid="search">{location.search}</output>
    </>
  );
}

function optionValues(select: HTMLSelectElement): string[] {
  return Array.from(select.options).map((option) => option.value);
}

describe("PeriodControls", () => {
  it("limits year options by first activity and updates URL params", async () => {
    const currentYear = new Date().getFullYear();
    const firstYear = currentYear - 2;
    const firstActivity = new Date(firstYear, 5, 15, 12).toISOString();
    server.use(http.get("*/apis/web/v1/first-activity", () => HttpResponse.json({ time: firstActivity })));

    const Stub = createRoutesStub([{ path: "/", Component: TestPage }]);

    renderWithProviders(
      <AppProvider>
        <Stub initialEntries={["/"]} />
      </AppProvider>,
    );

    const yearSelect = await screen.findByRole<HTMLSelectElement>("combobox", { name: "Year" });
    expect(optionValues(yearSelect)).toEqual(["", `${currentYear}`, `${currentYear - 1}`, `${firstYear}`]);

    const user = userEvent.setup();

    await user.selectOptions(yearSelect, `${firstYear}`);
    await waitFor(() => {
      const params = new URLSearchParams(screen.getByTestId("search").textContent ?? "");
      expect(params.get("year")).toBe(`${firstYear}`);
      expect(params.get("page")).toBe("1");
      expect(params.get("period")).toBeNull();
    });

    await user.selectOptions(screen.getByRole("combobox", { name: "Month" }), "2");
    await waitFor(() => {
      const params = new URLSearchParams(screen.getByTestId("search").textContent ?? "");
      expect(params.get("year")).toBe(`${firstYear}`);
      expect(params.get("month")).toBe("2");
      expect(params.get("page")).toBe("1");
      expect(params.get("period")).toBeNull();
    });

    await user.click(screen.getByRole("button", { name: "Week" }));
    await waitFor(() => {
      const params = new URLSearchParams(screen.getByTestId("search").textContent ?? "");
      expect(params.get("period")).toBe("week");
      expect(params.get("year")).toBeNull();
      expect(params.get("month")).toBeNull();
      expect(params.get("page")).toBe("1");
    });
  });

  it("defaults the year for month and week selections and resets date params on period change", async () => {
    const currentYear = new Date().getFullYear();
    const Stub = createRoutesStub([{ path: "/", Component: TestPage }]);

    renderWithProviders(
      <AppProvider>
        <Stub initialEntries={["/"]} />
      </AppProvider>,
    );

    const user = userEvent.setup();
    await screen.findByRole("combobox", { name: "Year" });

    await user.selectOptions(screen.getByRole("combobox", { name: "Month" }), "3");
    await waitFor(() => {
      const params = new URLSearchParams(screen.getByTestId("search").textContent ?? "");
      expect(params.get("year")).toBe(`${currentYear}`);
      expect(params.get("month")).toBe("3");
      expect(params.get("week")).toBeNull();
      expect(params.get("period")).toBeNull();
      expect(params.get("page")).toBe("1");
    });

    await user.selectOptions(screen.getByRole("combobox", { name: "Week" }), "10");
    await waitFor(() => {
      const params = new URLSearchParams(screen.getByTestId("search").textContent ?? "");
      expect(params.get("year")).toBe(`${currentYear}`);
      expect(params.get("month")).toBeNull();
      expect(params.get("week")).toBe("10");
      expect(params.get("period")).toBeNull();
      expect(params.get("page")).toBe("1");
    });

    await user.click(screen.getByRole("button", { name: "Year" }));
    await waitFor(() => {
      const params = new URLSearchParams(screen.getByTestId("search").textContent ?? "");
      expect(params.get("period")).toBe("year");
      expect(params.get("year")).toBeNull();
      expect(params.get("month")).toBeNull();
      expect(params.get("week")).toBeNull();
      expect(params.get("page")).toBe("1");
    });
  });
});
