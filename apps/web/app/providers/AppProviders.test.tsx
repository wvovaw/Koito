import { useQueryClient } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { AppProviders } from "./AppProviders";
import { createQueryClient } from "./queryClient";

describe("createQueryClient", () => {
  it("returns a fresh client with centralized query defaults", () => {
    const first = createQueryClient();
    const second = createQueryClient();

    expect(first).not.toBe(second);
    expect(first.getDefaultOptions().queries?.staleTime).toBe(30_000);
    expect(first.getDefaultOptions().queries?.retry).toBe(1);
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
});
