import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProviders } from "~/shared/providers/AppProviders";

import { server } from "../../test/mocks/server";
import RedirectsPage from "./RedirectsPage";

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
});
