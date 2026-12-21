import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProviders } from "~/shared/providers/AppProviders";

import { userFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { createTestQueryClient } from "../../../../test/render";
import Account from "./Account";

function renderAccount() {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([{ path: "/", Component: Account }]);
  const result = render(
    <AppProviders queryClient={queryClient}>
      <Stub initialEntries={["/"]} />
    </AppProviders>,
  );
  return { ...result, queryClient };
}

describe("Account", () => {
  it("logs out through the mutation, clears the session user and shows a toast", async () => {
    let logoutRequests = 0;
    server.use(
      http.post("*/apis/web/v1/logout", () => {
        logoutRequests += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const { queryClient } = renderAccount();
    await screen.findByRole("heading", { name: "Account" });
    expect(queryClient.getQueryData(["user"])).toEqual(userFixture);
    await userEvent.setup().click(screen.getByRole("button", { name: "Logout" }));

    await waitFor(() => expect(queryClient.getQueryData(["user"])).toBeNull());
    expect(await screen.findByText("Logged out.")).toBeInTheDocument();
    expect(logoutRequests).toBe(1);
  });

  it("disables action buttons while logout is pending and shows logout errors", async () => {
    let releaseLogout: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      releaseLogout = resolve;
    });
    server.use(
      http.post("*/apis/web/v1/logout", async () => {
        await gate;
        return HttpResponse.json({ error: "logout failed" }, { status: 500 });
      }),
    );

    const { queryClient } = renderAccount();
    await screen.findByRole("heading", { name: "Account" });
    const user = userEvent.setup();
    const logout = screen.getByRole("button", { name: "Logout" });
    await user.click(logout);

    expect(logout).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "Submit" }).every((button) => button.hasAttribute("disabled"))).toBe(
      true,
    );

    releaseLogout?.();

    expect(await screen.findByText("logout failed")).toBeInTheDocument();
    await waitFor(() => expect(logout).toBeEnabled());
    expect(queryClient.getQueryData(["user"])).toEqual(userFixture);
    expect(screen.queryByText("Logged out.")).not.toBeInTheDocument();
  });

  it("disables logout and both submit buttons while an update is pending", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/user", () => HttpResponse.json(userFixture)),
      http.patch("*/apis/web/v1/user", async () => {
        await gate;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderAccount();
    await screen.findByRole("heading", { name: "Account" });
    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Update username"), "renamed");
    const submits = screen.getAllByRole("button", { name: "Submit" });
    await user.click(submits[0]);

    expect(submits.every((button) => button.hasAttribute("disabled"))).toBe(true);
    expect(screen.getByRole("button", { name: "Logout" })).toBeDisabled();

    release?.();

    expect(await screen.findByText("sucessfully updated user")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("button", { name: "Logout" })).toBeEnabled());
    expect(screen.getAllByRole("button", { name: "Submit" }).every((button) => !button.hasAttribute("disabled"))).toBe(
      true,
    );
  });

  it("updates the username, resets the form and updates the app context", async () => {
    let username = "admin";
    const patches: unknown[] = [];
    server.use(
      http.get("*/apis/web/v1/user", () => HttpResponse.json({ ...userFixture, username })),
      http.patch("*/apis/web/v1/user", async ({ request }) => {
        const body = (await request.json()) as { username?: string; password?: string };
        patches.push(body);
        if (body.username) {
          username = body.username;
        }
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderAccount();
    await screen.findByRole("heading", { name: "Account" });
    expect(screen.getByText("admin")).toBeInTheDocument();

    const user = userEvent.setup();
    const usernameInput = screen.getByLabelText("Update username");
    await user.type(usernameInput, "renamed");
    await user.click(screen.getAllByRole("button", { name: "Submit" })[0]);

    expect(await screen.findByText("sucessfully updated user")).toBeInTheDocument();
    expect(patches).toEqual([{ username: "renamed", password: "" }]);
    expect(usernameInput).toHaveValue("");
    await waitFor(() => expect(screen.getByText("renamed")).toBeInTheDocument());
  });

  it("requires password confirmation before submitting a new password", async () => {
    const patches: unknown[] = [];
    server.use(
      http.get("*/apis/web/v1/user", () => HttpResponse.json(userFixture)),
      http.patch("*/apis/web/v1/user", async ({ request }) => {
        patches.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderAccount();
    await screen.findByRole("heading", { name: "Account" });
    const user = userEvent.setup();
    const passwordInput = screen.getByLabelText("Update password");
    const confirmInput = screen.getByLabelText("Confirm new password");
    const submit = screen.getAllByRole("button", { name: "Submit" })[1];

    await user.type(passwordInput, "newpass");
    await user.click(submit);

    expect(await screen.findByText("confirm your new password before submitting")).toBeInTheDocument();
    expect(patches).toEqual([]);
    expect(passwordInput).toHaveValue("newpass");

    await user.type(confirmInput, "newpass");
    await user.click(submit);

    await waitFor(() => expect(patches).toEqual([{ username: "", password: "newpass" }]));
    expect(await screen.findByText("sucessfully updated user")).toBeInTheDocument();
    expect(passwordInput).toHaveValue("");
    expect(confirmInput).toHaveValue("");
  });

  it("shows update errors and keeps the entered username", async () => {
    server.use(
      http.get("*/apis/web/v1/user", () => HttpResponse.json(userFixture)),
      http.patch("*/apis/web/v1/user", () => HttpResponse.json({ error: "username already taken" }, { status: 409 })),
    );

    renderAccount();
    await screen.findByRole("heading", { name: "Account" });
    const user = userEvent.setup();
    const usernameInput = screen.getByLabelText("Update username");
    await user.type(usernameInput, "taken");
    await user.click(screen.getAllByRole("button", { name: "Submit" })[0]);

    expect(await screen.findByText("username already taken")).toBeInTheDocument();
    expect(usernameInput).toHaveValue("taken");
    expect(screen.queryByText("sucessfully updated user")).not.toBeInTheDocument();
  });
});
