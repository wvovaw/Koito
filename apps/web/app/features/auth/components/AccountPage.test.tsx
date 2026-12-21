import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProviders } from "~/shared/providers/AppProviders";

import { server } from "../../../../test/mocks/server";
import { createTestQueryClient } from "../../../../test/render";
import AccountPage from "./AccountPage";

function renderAccountPage() {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([{ path: "/", Component: AccountPage }]);
  return render(
    <AppProviders queryClient={queryClient}>
      <Stub initialEntries={["/"]} />
    </AppProviders>,
  );
}

describe("AccountPage", () => {
  it("renders account controls for a logged-in user", async () => {
    renderAccountPage();

    expect(await screen.findByRole("heading", { name: "Account" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Update User" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Logout" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Log In" })).not.toBeInTheDocument();
  });

  it("renders the login form for a guest", async () => {
    server.use(http.get("*/apis/web/v1/user", () => HttpResponse.json({ error: "unauthorized" }, { status: 401 })));

    renderAccountPage();

    expect(await screen.findByRole("heading", { name: "Log In" })).toBeInTheDocument();
    expect(screen.getByLabelText("Username")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Account" })).not.toBeInTheDocument();
  });
});
