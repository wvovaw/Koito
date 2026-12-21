import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProviders } from "~/shared/providers/AppProviders";

import { userFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { createTestQueryClient } from "../../../../test/render";
import AccountPage from "./AccountPage";

function renderAccountPage() {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([{ path: "/", Component: AccountPage }]);
  const result = render(
    <AppProviders queryClient={queryClient}>
      <Stub initialEntries={["/"]} />
    </AppProviders>,
  );
  return { ...result, queryClient };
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

  it("refreshes the session user after login without reloading the page", async () => {
    let loggedIn = false;
    server.use(
      http.get("*/apis/web/v1/user", () =>
        loggedIn ? HttpResponse.json(userFixture) : HttpResponse.json({ error: "unauthorized" }, { status: 401 }),
      ),
      http.post("*/apis/web/v1/login", () => {
        loggedIn = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const { queryClient } = renderAccountPage();
    expect(await screen.findByRole("heading", { name: "Log In" })).toBeInTheDocument();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Username"), "admin");
    await user.type(screen.getByLabelText("Password"), "secret");
    await user.click(screen.getByRole("button", { name: "Login" }));

    expect(await screen.findByRole("heading", { name: "Account" })).toBeInTheDocument();
    expect(await screen.findByText("Logged in.")).toBeInTheDocument();
    expect(queryClient.getQueryData(["user"])).toEqual(userFixture);
  });

  it("clears the session user and shows the login form after logout", async () => {
    server.use(http.post("*/apis/web/v1/logout", () => new HttpResponse(null, { status: 204 })));

    const { queryClient } = renderAccountPage();
    expect(await screen.findByRole("heading", { name: "Account" })).toBeInTheDocument();

    await userEvent.setup().click(screen.getByRole("button", { name: "Logout" }));

    expect(await screen.findByRole("heading", { name: "Log In" })).toBeInTheDocument();
    expect(await screen.findByText("Logged out.")).toBeInTheDocument();
    await waitFor(() => expect(queryClient.getQueryData(["user"])).toBeNull());
  });
});
