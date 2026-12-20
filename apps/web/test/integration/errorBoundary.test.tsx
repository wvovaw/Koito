import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { ErrorBoundary } from "~/components/ErrorBoundary";

import { server } from "../mocks/server";

function ThrowingComponent(): never {
  throw new Error("boom");
}

describe("ErrorBoundary", () => {
  it("renders the error UI and allows opening Settings → API Keys", async () => {
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () =>
        HttpResponse.json([{ id: 1, label: "fixture key", created_at: "2026-01-01T00:00:00Z" }]),
      ),
    );

    const Stub = createRoutesStub([{ path: "/", Component: ThrowingComponent, ErrorBoundary }]);
    const user = userEvent.setup();
    render(<Stub initialEntries={["/"]} />);

    expect(await screen.findByRole("heading", { level: 1, name: "Oops!" })).toBeInTheDocument();
    expect(screen.getByText("boom")).toBeInTheDocument();
    expect(screen.getByRole("img")).toHaveAttribute("src", "/yuu.jpg");

    const nav = screen.getByRole("navigation", { name: "Main" });
    await user.click(within(nav).getByRole("button", { name: "Settings" }));
    await user.click(await screen.findByRole("tab", { name: "API Keys" }));

    expect(await screen.findByPlaceholderText("Add a label for a new API key")).toBeInTheDocument();
    expect(await screen.findByText(/fixture key/)).toBeInTheDocument();
    expect(screen.queryByText(/No QueryClient set/)).not.toBeInTheDocument();
  });
});
