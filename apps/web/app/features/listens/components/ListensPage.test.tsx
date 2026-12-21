import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProvider } from "~/shared/providers/AppProvider";

import { listensFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import { ListensPage } from "./ListensPage";

function renderListens(entry = "/listens") {
  const Stub = createRoutesStub([{ path: "/listens", Component: ListensPage }]);
  return renderWithProviders(
    <AppProvider>
      <Stub initialEntries={[entry]} />
    </AppProvider>,
  );
}

describe("ListensPage", () => {
  it("preserves URL period/filter params and paginates through the listens endpoint", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/listens", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url);
        return HttpResponse.json({
          ...listensFixture,
          current_page: Number(url.searchParams.get("page")),
        });
      }),
    );

    renderListens("/listens?period=week&year=2025&month=3&week=10&page=2&limit=28&artist_id=3&album_id=4&track_id=5");

    expect(await screen.findByText("Fixture Listen One")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Last Played" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/listens");
    expect(requests[0].searchParams.get("page")).toBe("2");
    expect(requests[0].searchParams.get("period")).toBe("week");
    expect(requests[0].searchParams.get("year")).toBe("2025");
    expect(requests[0].searchParams.get("month")).toBe("3");
    expect(requests[0].searchParams.get("week")).toBe("10");
    expect(requests[0].searchParams.get("limit")).toBe("28");
    expect(requests[0].searchParams.get("artist_id")).toBe("3");
    expect(requests[0].searchParams.get("album_id")).toBe("4");
    expect(requests[0].searchParams.get("track_id")).toBe("5");
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeEnabled();

    const user = userEvent.setup();
    await user.click(screen.getAllByRole("button", { name: "Next" })[0]);

    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests[1].searchParams.get("page")).toBe("3");
    expect(requests[1].searchParams.get("period")).toBe("week");
  });

  it("deletes a listen after confirmation and hides it from the page", async () => {
    const deletedPaths: string[] = [];
    server.use(
      http.delete("*/apis/web/v1/listens/:id", ({ request }) => {
        const url = new URL(request.url);
        deletedPaths.push(url.pathname);
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderListens();

    expect(await screen.findByText("Fixture Listen One")).toBeInTheDocument();
    const user = userEvent.setup();

    await user.click(screen.getAllByRole("button", { name: "Delete" })[0]);
    await user.click(screen.getByRole("button", { name: "Confirm delete" }));

    await waitFor(() => expect(deletedPaths).toEqual(["/apis/web/v1/listens/1001"]));
    await waitFor(() => expect(screen.queryByText("Fixture Listen One")).not.toBeInTheDocument());
    expect(screen.getByText("Fixture Listen Two")).toBeInTheDocument();
  });

  it("opens the track merge modal from a listen row", async () => {
    renderListens();

    expect(await screen.findByText("Fixture Listen One")).toBeInTheDocument();
    const user = userEvent.setup();

    await user.click(screen.getAllByRole("button", { name: "Merge track" })[0]);

    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("keeps listens read-only for guests", async () => {
    server.use(http.get("*/apis/web/v1/user", () => HttpResponse.json({ error: "unauthorized" }, { status: 401 })));

    renderListens();

    expect(await screen.findByText("Fixture Listen One")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Merge track" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "More actions" })).not.toBeInTheDocument();
  });
});
