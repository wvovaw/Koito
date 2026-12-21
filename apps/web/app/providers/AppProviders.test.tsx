import { useQueryClient } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useTheme } from "~/features/theme";
import { ApiError } from "~/shared/api/client";
import { createQueryClient } from "~/shared/providers/queryClient";

import { AppProviders } from "./AppProviders";

function ThemeProbe() {
  const { themeName } = useTheme();
  return <span data-testid="theme-name">{themeName}</span>;
}

describe("createQueryClient", () => {
  it("returns a fresh client with centralized query defaults", () => {
    const first = createQueryClient();
    const second = createQueryClient();
    const retry = first.getDefaultOptions().queries?.retry;

    expect(first).not.toBe(second);
    expect(first.getDefaultOptions().queries?.staleTime).toBe(30_000);
    expect(retry).toEqual(expect.any(Function));
    expect(typeof retry === "function" ? retry(0, new ApiError("unauthorized", { status: 401 })) : undefined).toBe(
      false,
    );
  });

  it("does not retry 4xx or aborted requests and retries transient errors once", () => {
    const retry = createQueryClient().getDefaultOptions().queries?.retry;
    if (typeof retry !== "function") throw new Error("default retry strategy is missing");

    expect(retry(0, new ApiError("unauthorized", { status: 401 }))).toBe(false);
    expect(retry(0, new ApiError("forbidden", { status: 403 }))).toBe(false);
    expect(retry(0, new ApiError("bad request", { status: 400 }))).toBe(false);
    expect(retry(0, new ApiError("aborted", { status: 0, aborted: true }))).toBe(false);
    expect(retry(0, new ApiError("boom", { status: 500 }))).toBe(true);
    expect(retry(1, new ApiError("boom", { status: 500 }))).toBe(false);
    expect(retry(0, new Error("network"))).toBe(true);
    expect(retry(1, new Error("network"))).toBe(false);
  });

  it("allows overriding query defaults", () => {
    const client = createQueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    });

    expect(client.getDefaultOptions().queries?.retry).toBe(false);
    expect(client.getDefaultOptions().queries?.staleTime).toBe(Infinity);
  });
});

describe("AppProviders", () => {
  it("uses the provided query client", async () => {
    const queryClient = createQueryClient();

    function Probe() {
      const client = useQueryClient();
      return <span>{client === queryClient ? "same client" : "other client"}</span>;
    }

    render(
      <AppProviders queryClient={queryClient}>
        <Probe />
      </AppProviders>,
    );

    expect(await screen.findByText("same client")).toBeInTheDocument();
  });

  it("provides theme context to descendants", async () => {
    render(
      <AppProviders>
        <ThemeProbe />
      </AppProviders>,
    );

    expect(await screen.findByTestId("theme-name")).toHaveTextContent("yuu");
  });
});
