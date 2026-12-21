import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, useLocation } from "react-router";
import { describe, expect, it } from "vitest";

import { RedirectsPage } from "~/features/redirects";
import { AppProviders } from "~/shared/providers/AppProviders";

import { server } from "../../test/mocks/server";

const image = { xs: "", small: "", medium: "", large: "", xl: "" };

function redirect(id: number, title: string, enabled: boolean) {
  return {
    id,
    source_artist: "Source Artist",
    source_title: title,
    target_track_id: 100 + id,
    target_title: `Target ${id}`,
    target_artist: "Target Artist",
    target_image: image,
    origin: "manual",
    enabled,
    created_at: "2026-01-01T00:00:00Z",
  };
}

function RedirectsHost() {
  const location = useLocation();
  return (
    <>
      <RedirectsPage />
      <output data-testid="search">{location.search}</output>
    </>
  );
}

describe("RedirectsPage", () => {
  it("renders a description meta tag with name and the empty state", async () => {
    server.use(http.get("*/apis/web/v1/redirects", () => HttpResponse.json([])));
    const Stub = createRoutesStub([{ path: "/redirects", Component: RedirectsPage }]);

    render(
      <AppProviders>
        <Stub initialEntries={["/redirects"]} />
      </AppProviders>,
    );

    expect(await screen.findByRole("heading", { name: "Redirects" })).toBeInTheDocument();
    expect(await screen.findByText("No redirects yet")).toBeInTheDocument();

    const meta = document.querySelector('meta[name="description"]');
    expect(meta).toHaveAttribute("content", "Scrobble redirect rules in Koito");
    expect(document.querySelector('meta[property="description"]')).toBeNull();
  });

  it("uses the URL filter param as the source of truth for redirect filters", async () => {
    server.use(
      http.get("*/apis/web/v1/redirects", () =>
        HttpResponse.json([redirect(1, "Active Source", true), redirect(2, "Paused Source", false)]),
      ),
    );
    const Stub = createRoutesStub([{ path: "/redirects", Component: RedirectsHost }]);
    render(
      <AppProviders>
        <Stub initialEntries={["/redirects?filter=paused"]} />
      </AppProviders>,
    );

    expect(await screen.findByText("Paused Source")).toBeInTheDocument();
    expect(screen.queryByText("Active Source")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Paused/ })).toHaveAttribute("aria-pressed", "true");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^Active/ }));
    expect(await screen.findByText("Active Source")).toBeInTheDocument();
    expect(screen.queryByText("Paused Source")).not.toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId("search")).toHaveTextContent("?filter=active"));

    await user.click(screen.getByRole("button", { name: /^All/ }));
    expect(await screen.findByText("Paused Source")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId("search")).toHaveTextContent(""));
  });
});
