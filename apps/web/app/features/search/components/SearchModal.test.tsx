import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { createRoutesStub, useParams } from "react-router";
import { describe, expect, it } from "vitest";

import { artistAlpha, searchResponseFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import SearchModal from "./SearchModal";

function SearchHarness() {
  const [open, setOpen] = useState(true);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Open search
      </button>
      <SearchModal open={open} setOpen={setOpen} />
    </>
  );
}

function MediaRoute({ label }: { label: string }) {
  const { id } = useParams();
  return (
    <h1>
      {label} route {id}
    </h1>
  );
}

function renderSearch() {
  const Stub = createRoutesStub([
    { path: "/", Component: SearchHarness },
    { path: "/artist/:id", Component: () => <MediaRoute label="Artist" /> },
    { path: "/album/:id", Component: () => <MediaRoute label="Album" /> },
    { path: "/track/:id", Component: () => <MediaRoute label="Track" /> },
  ]);
  return renderWithProviders(<Stub initialEntries={["/"]} />);
}

const searchInputName = /search for an artist, album, or track/i;

describe("SearchModal", () => {
  it("queries the typed search endpoint and renders artists, albums, and tracks", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/search", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(searchResponseFixture);
      }),
    );

    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    const user = userEvent.setup();
    await user.type(input, "alpha");

    expect(await screen.findByRole("heading", { name: "Artists" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Albums" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Tracks" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Fixture Artist Alpha/ })).toHaveAttribute("href", "/artist/1");
    expect(screen.getByRole("link", { name: /Fixture Album Alpha/ })).toHaveAttribute("href", "/album/10");
    expect(screen.getByRole("link", { name: /Fixture Track Alpha/ })).toHaveAttribute("href", "/track/20");
    expect(screen.getByText("Fixture Album Artist")).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Artist")).toBeInTheDocument();

    await waitFor(() => {
      expect(
        requests.some((url) => url.pathname === "/apis/web/v1/search" && url.searchParams.get("q") === "alpha"),
      ).toBe(true);
    });

    await user.click(screen.getByRole("link", { name: /Fixture Artist Alpha/ }));

    expect(await screen.findByRole("heading", { name: "Artist route 1" })).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole("textbox", { name: searchInputName })).not.toBeInTheDocument());
  });

  it.each([
    [/Fixture Album Alpha/, "Album route 10"],
    [/Fixture Track Alpha/, "Track route 20"],
  ])("navigates to %s and closes the modal", async (linkName, routeHeading) => {
    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    const user = userEvent.setup();
    await user.type(input, "alpha");

    const link = await screen.findByRole("link", { name: linkName });
    await user.click(link);

    expect(await screen.findByRole("heading", { name: routeHeading })).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole("textbox", { name: searchInputName })).not.toBeInTheDocument());
  });

  it("supports id: lookups", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/search", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url);
        if (url.searchParams.get("q") === "id:1") {
          return HttpResponse.json({ artists: [artistAlpha], albums: [], tracks: [] });
        }
        return HttpResponse.json(searchResponseFixture);
      }),
    );

    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    fireEvent.change(input, { target: { value: "id:1" } });

    expect(await screen.findByRole("heading", { name: "Artists" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Fixture Artist Alpha/ })).toHaveAttribute("href", "/artist/1");
    expect(screen.queryByRole("heading", { name: "Albums" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Tracks" })).not.toBeInTheDocument();
    await waitFor(() => expect(requests.some((url) => url.searchParams.get("q") === "id:1")).toBe(true));
  });

  it("focuses the input, traps Tab inside the dialog, and closes on Escape", async () => {
    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    const dialog = screen.getByRole("dialog", { name: "Search" });
    await waitFor(() => expect(input).toHaveFocus());
    expect(dialog).toContainElement(input);

    const user = userEvent.setup();
    await user.tab();
    expect(screen.getByRole("button", { name: "Close" })).toHaveFocus();
    await user.tab();
    expect(input).toHaveFocus();

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("textbox", { name: searchInputName })).not.toBeInTheDocument());
  });

  it("closes on Escape, clears the query, and can be reopened", async () => {
    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    const user = userEvent.setup();
    await user.type(input, "alpha");
    expect(await screen.findByRole("heading", { name: "Artists" })).toBeInTheDocument();

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("textbox", { name: searchInputName })).not.toBeInTheDocument());

    await user.click(screen.getByRole("button", { name: "Open search" }));
    expect(await screen.findByRole("textbox", { name: searchInputName })).toHaveValue("");
    expect(screen.queryByRole("heading", { name: "Artists" })).not.toBeInTheDocument();
  });

  it("closes when clicking outside the modal", async () => {
    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    const user = userEvent.setup();
    await user.type(input, "alpha");
    expect(await screen.findByRole("heading", { name: "Artists" })).toBeInTheDocument();

    fireEvent.mouseDown(document.body);
    await waitFor(() => expect(screen.queryByRole("textbox", { name: searchInputName })).not.toBeInTheDocument());
  });

  it("stays open without results when the search request fails", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/search", ({ request }) => {
        requests.push(new URL(request.url).searchParams.get("q") ?? "");
        return HttpResponse.json({ error: "search failed" }, { status: 500 });
      }),
    );

    renderSearch();

    const input = await screen.findByRole("textbox", { name: searchInputName });
    fireEvent.change(input, { target: { value: "broken" } });
    await waitFor(() => expect(requests).toContain("broken"));

    expect(screen.queryByRole("heading", { name: "Artists" })).not.toBeInTheDocument();
    expect(input).toBeInTheDocument();
  });
});
