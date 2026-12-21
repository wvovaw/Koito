import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Meta, createRoutesStub, useLocation } from "react-router";
import { describe, expect, it } from "vitest";

import type { TrackRedirect } from "~/shared/api/client";

import { RedirectsPage } from "~/features/redirects";
import { AppProvider } from "~/shared/providers/AppProvider";

import { server } from "../../test/mocks/server";
import { renderWithProviders } from "../../test/render";
import { meta as redirectsMeta } from "./RedirectsPage";

const image = {
  xs: "/image/xs/1",
  small: "/image/small/1",
  medium: "/image/medium/1",
  large: "/image/large/1",
  xl: "/image/xl/1",
};

function redirect(id: number, title: string, enabled: boolean, overrides: Partial<TrackRedirect> = {}): TrackRedirect {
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
    ...overrides,
  };
}

function RedirectsHost() {
  const location = useLocation();
  return (
    <>
      <Meta />
      <RedirectsPage />
      <output data-testid="search">{location.search}</output>
    </>
  );
}

function renderRedirects(entry = "/redirects") {
  const Stub = createRoutesStub([
    { path: "/redirects", Component: RedirectsHost, meta: (args) => redirectsMeta(args as never) },
  ]);
  return renderWithProviders(
    <AppProvider>
      <Stub initialEntries={[entry]} />
    </AppProvider>,
  );
}

function locationParams() {
  return new URLSearchParams(screen.getByTestId("search").textContent ?? "");
}

describe("RedirectsPage", () => {
  it("renders the redirects title, description meta tag and empty state", async () => {
    server.use(http.get("*/apis/web/v1/redirects", () => HttpResponse.json([])));
    renderRedirects();

    expect(await screen.findByRole("heading", { name: "Redirects" })).toBeInTheDocument();
    expect(await screen.findByText("No redirects yet")).toBeInTheDocument();

    expect(document.title).toBe("Redirects - Koito");
    const meta = document.querySelector('meta[name="description"]');
    expect(meta).toHaveAttribute(
      "content",
      "Incoming scrobbles that match a source are saved to the target track instead. Disable a rule to pause it without deleting it.",
    );
    expect(document.querySelector('meta[property="description"]')).toBeNull();
    expect(document.querySelector('meta[property="og:title"]')).toHaveAttribute("content", "Redirects - Koito");
  });

  it("uses the URL filter param as the source of truth for redirect filters", async () => {
    server.use(
      http.get("*/apis/web/v1/redirects", () =>
        HttpResponse.json([redirect(1, "Active Source", true), redirect(2, "Paused Source", false)]),
      ),
    );
    renderRedirects("/redirects?filter=paused");

    expect(await screen.findByText("Paused Source")).toBeInTheDocument();
    expect(screen.queryByText("Active Source")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Paused/ })).toHaveAttribute("aria-pressed", "true");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^Active/ }));
    expect(await screen.findByText("Active Source")).toBeInTheDocument();
    expect(screen.queryByText("Paused Source")).not.toBeInTheDocument();
    expect(locationParams().get("filter")).toBe("active");

    await user.click(screen.getByRole("button", { name: /^All/ }));
    expect(await screen.findByText("Paused Source")).toBeInTheDocument();
    expect(locationParams().get("filter")).toBeNull();
  });

  it("shows filter counts and the active-rule summary", async () => {
    server.use(
      http.get("*/apis/web/v1/redirects", () =>
        HttpResponse.json([redirect(1, "Active Source", true), redirect(2, "Paused Source", false)]),
      ),
    );
    renderRedirects();

    expect(await screen.findByText("Active Source")).toBeInTheDocument();
    expect(screen.getByText("1 active rule")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^All/ })).toHaveTextContent(/All\s*2/);
    expect(screen.getByRole("button", { name: /^Active/ })).toHaveTextContent(/Active\s*1/);
    expect(screen.getByRole("button", { name: /^Paused/ })).toHaveTextContent(/Paused\s*1/);
    expect(screen.getByText("Showing 2 of 2")).toBeInTheDocument();
  });

  it("shows loading cards until redirects resolve", async () => {
    let release!: () => void;
    let requested = false;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/redirects", async () => {
        requested = true;
        await gate;
        return HttpResponse.json([redirect(1, "Active Source", true)]);
      }),
    );
    renderRedirects();

    await waitFor(() => expect(requested).toBe(true));
    expect(document.querySelectorAll(".animate-pulse")).toHaveLength(3);
    expect(screen.queryByText("No redirects yet")).not.toBeInTheDocument();

    release();
    expect(await screen.findByText("Active Source")).toBeInTheDocument();
    expect(document.querySelectorAll(".animate-pulse")).toHaveLength(0);
  });

  it("shows the API error when redirects fail to load", async () => {
    server.use(
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json({ error: "redirects down" }, { status: 500 })),
    );
    renderRedirects();

    expect(await screen.findByText("redirects down")).toBeInTheDocument();
    expect(screen.queryByText("No redirects yet")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^All/ })).not.toBeInTheDocument();
  });

  it.each([
    { filter: "active", item: redirect(1, "Paused Source", false), emptyText: "No active redirects." },
    { filter: "paused", item: redirect(1, "Active Source", true), emptyText: "No paused redirects." },
  ])("shows '$emptyText' when the $filter filter has no matches", async ({ filter, item, emptyText }) => {
    server.use(http.get("*/apis/web/v1/redirects", () => HttpResponse.json([item])));
    renderRedirects(`/redirects?filter=${filter}`);

    expect(await screen.findByText(emptyText)).toBeInTheDocument();
    expect(screen.queryByText(item.source_title)).not.toBeInTheDocument();
    expect(screen.getByText("Showing 0 of 1")).toBeInTheDocument();
  });

  it("pauses a redirect with a PATCH and disables card actions while pending", async () => {
    let items = [redirect(1, "Active Source", true)];
    const patches: { path: string; body: unknown }[] = [];
    let patchRequested = false;
    let releasePatch!: () => void;
    const gate = new Promise<void>((resolve) => {
      releasePatch = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json(items)),
      http.patch("*/apis/web/v1/redirects/:id", async ({ request }) => {
        const url = new URL(request.url);
        const body = (await request.json()) as { enabled: boolean };
        patches.push({ path: url.pathname, body });
        patchRequested = true;
        await gate;
        items = items.map((item) => (item.id === 1 ? Object.assign({}, item, { enabled: body.enabled }) : item));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderRedirects();

    expect(await screen.findByText("Active Source")).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole("switch", { name: "Pause redirect" }));
    await waitFor(() => expect(patchRequested).toBe(true));
    expect(patches).toEqual([{ path: "/apis/web/v1/redirects/1", body: { enabled: false } }]);

    const toggle = screen.getByRole("switch", { name: "Pause redirect" });
    await waitFor(() => expect(toggle).toBeDisabled());
    expect(screen.getByRole("button", { name: "Delete redirect" })).toBeDisabled();

    releasePatch();
    expect(await screen.findByRole("switch", { name: "Enable redirect" })).toHaveAttribute("aria-checked", "false");
    expect(within(screen.getByRole("article")).getByText("Paused")).toBeInTheDocument();
  });

  it("enables a paused redirect", async () => {
    let items = [redirect(2, "Paused Source", false)];
    const patches: { path: string; body: unknown }[] = [];
    server.use(
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json(items)),
      http.patch("*/apis/web/v1/redirects/:id", async ({ request }) => {
        const body = (await request.json()) as { enabled: boolean };
        patches.push({ path: new URL(request.url).pathname, body });
        items = items.map((item) => Object.assign({}, item, { enabled: body.enabled }));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderRedirects();

    expect(await screen.findByText("Paused Source")).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole("switch", { name: "Enable redirect" }));

    await waitFor(() => expect(patches).toHaveLength(1));
    expect(patches[0]).toEqual({ path: "/apis/web/v1/redirects/2", body: { enabled: true } });
    expect(await screen.findByRole("switch", { name: "Pause redirect" })).toHaveAttribute("aria-checked", "true");
    expect(within(screen.getByRole("article")).getByText("Active")).toBeInTheDocument();
  });

  it("shows an error when toggling a redirect fails", async () => {
    server.use(
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json([redirect(1, "Active Source", true)])),
      http.patch("*/apis/web/v1/redirects/:id", () => HttpResponse.json({ error: "toggle failed" }, { status: 500 })),
    );
    renderRedirects();

    expect(await screen.findByText("Active Source")).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole("switch", { name: "Pause redirect" }));

    expect(await screen.findByText("failed to update redirect")).toBeInTheDocument();
    expect(screen.getByRole("switch", { name: "Pause redirect" })).toHaveAttribute("aria-checked", "true");
  });

  it("deletes a redirect only after the second confirmation click", async () => {
    let items = [redirect(1, "First Source", true), redirect(2, "Second Source", true)];
    const deletedPaths: string[] = [];
    server.use(
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json(items)),
      http.delete("*/apis/web/v1/redirects/:id", ({ request }) => {
        const path = new URL(request.url).pathname;
        deletedPaths.push(path);
        const id = Number(path.split("/").pop());
        items = items.filter((item) => item.id !== id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderRedirects();

    expect(await screen.findByText("First Source")).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getAllByRole("button", { name: "Delete redirect" })[0]);

    expect(deletedPaths).toEqual([]);
    expect(screen.getByRole("button", { name: "Confirm delete redirect" })).toBeInTheDocument();
    expect(screen.getByText("Confirm")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Confirm delete redirect" }));
    await waitFor(() => expect(deletedPaths).toEqual(["/apis/web/v1/redirects/1"]));
    await waitFor(() => expect(screen.queryByText("First Source")).not.toBeInTheDocument());
    expect(screen.getByText("Second Source")).toBeInTheDocument();
  });

  it("shows an error when deleting a redirect fails", async () => {
    server.use(
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json([redirect(1, "First Source", true)])),
      http.delete("*/apis/web/v1/redirects/:id", () => HttpResponse.json({ error: "delete failed" }, { status: 500 })),
    );
    renderRedirects();

    expect(await screen.findByText("First Source")).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Delete redirect" }));
    await user.click(screen.getByRole("button", { name: "Confirm delete redirect" }));

    expect(await screen.findByText("failed to delete redirect")).toBeInTheDocument();
    expect(screen.getByText("First Source")).toBeInTheDocument();
  });

  it("hides edit controls for unauthenticated visitors", async () => {
    server.use(
      http.get("*/apis/web/v1/user", () => HttpResponse.json({ error: "unauthorized" }, { status: 401 })),
      http.get("*/apis/web/v1/redirects", () => HttpResponse.json([redirect(1, "Public Source", true)])),
    );
    renderRedirects();

    expect(await screen.findByText("Public Source")).toBeInTheDocument();
    expect(screen.getByText("1 active rule")).toBeInTheDocument();
    expect(screen.getByText(/read-only view/i)).toBeInTheDocument();
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /delete redirect/i })).not.toBeInTheDocument();
  });
});
