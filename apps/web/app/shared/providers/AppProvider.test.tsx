import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { apiClient, unwrap } from "~/shared/api/client";

import { configFixture, firstActivityFixture, userFixture } from "../../../test/mocks/fixtures";
import { server } from "../../../test/mocks/server";
import { renderWithProviders } from "../../../test/render";
import { AppProvider, useAppContext } from "./AppProvider";

function Probe() {
  const { user, defaultTheme, firstActivity, setUsername } = useAppContext();
  return (
    <div>
      <span data-testid="user">{user ? user.username : "guest"}</span>
      <span data-testid="theme">{defaultTheme}</span>
      <span data-testid="first-activity">{firstActivity ? firstActivity.toISOString() : "none"}</span>
      <button type="button" onClick={() => setUsername("renamed")}>
        Rename
      </button>
      <button
        type="button"
        onClick={() => {
          void apiClient
            .GET("/apis/web/v1/user/apikeys")
            .then(unwrap)
            .catch(() => {});
        }}
      >
        Request API keys
      </button>
    </div>
  );
}

function renderProvider() {
  return renderWithProviders(
    <AppProvider>
      <Probe />
    </AppProvider>,
  );
}

describe("AppProvider", () => {
  it("loads user, config and first activity and updates the username", async () => {
    renderProvider();

    expect(await screen.findByTestId("user")).toHaveTextContent(userFixture.username);
    expect(screen.getByTestId("theme")).toHaveTextContent(configFixture.default_theme);
    await waitFor(() =>
      expect(screen.getByTestId("first-activity")).toHaveTextContent(new Date(firstActivityFixture.time).toISOString()),
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await userEvent.setup().click(screen.getByRole("button", { name: "Rename" }));
    expect(screen.getByTestId("user")).toHaveTextContent("renamed");
  });

  it("shows a config error, retries, recovers and handles a repeated failure", async () => {
    let configRequests = 0;
    let failConfig = true;
    server.use(
      http.get("*/apis/web/v1/config", () => {
        configRequests += 1;
        return failConfig ? HttpResponse.json({ error: "boom" }, { status: 500 }) : HttpResponse.json(configFixture);
      }),
    );

    renderProvider();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/failed to load configuration/i);
    expect(alert).toHaveTextContent("boom");
    expect(screen.queryByTestId("user")).not.toBeInTheDocument();
    expect(configRequests).toBe(1);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(configRequests).toBe(2));
    expect(await screen.findByRole("alert")).toHaveTextContent("boom");
    expect(screen.queryByTestId("user")).not.toBeInTheDocument();

    failConfig = false;
    await user.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(configRequests).toBe(3));
    expect(await screen.findByTestId("theme")).toHaveTextContent(configFixture.default_theme);
    expect(screen.getByTestId("user")).toHaveTextContent(userFixture.username);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it.each([
    ["401 JSON", () => HttpResponse.json({ error: "unauthorized" }, { status: 401 })],
    ["500 non-JSON", () => HttpResponse.text("upstream error", { status: 500 })],
  ])("treats a %s user response as logged out", async (_label, response) => {
    server.use(http.get("*/apis/web/v1/user", response));

    renderProvider();

    expect(await screen.findByTestId("user")).toHaveTextContent("guest");
    expect(screen.getByTestId("theme")).toHaveTextContent(configFixture.default_theme);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("keeps rendering when first-activity fails", async () => {
    server.use(http.get("*/apis/web/v1/first-activity", () => HttpResponse.text("no listens", { status: 500 })));

    renderProvider();

    expect(await screen.findByTestId("user")).toHaveTextContent(userFixture.username);
    expect(screen.getByTestId("theme")).toHaveTextContent(configFixture.default_theme);
    expect(screen.getByTestId("first-activity")).toHaveTextContent("none");
  });

  it("clears the session user and cache and shows a toast when a request returns 401", async () => {
    let requests = 0;
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => {
        requests += 1;
        return HttpResponse.json({ error: "unauthorized" }, { status: 401 });
      }),
    );

    const { queryClient } = renderWithProviders(
      <AppProvider>
        <Probe />
      </AppProvider>,
    );
    expect(await screen.findByTestId("user")).toHaveTextContent(userFixture.username);
    queryClient.setQueryData(["secret"], "cached");

    await userEvent.setup().click(screen.getByRole("button", { name: "Request API keys" }));

    expect(await screen.findByText(/session has expired/i)).toBeInTheDocument();
    expect(screen.getByTestId("user")).toHaveTextContent("guest");
    expect(queryClient.getQueryData(["secret"])).toBeUndefined();
    expect(queryClient.getQueryData(["config"])).toEqual(configFixture);
    expect(requests).toBe(1);
  });

  it("keeps the session user and shows a toast when a request returns 403", async () => {
    let requests = 0;
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => {
        requests += 1;
        return HttpResponse.json({ error: "cross-origin request forbidden" }, { status: 403 });
      }),
    );

    renderProvider();
    expect(await screen.findByTestId("user")).toHaveTextContent(userFixture.username);

    await userEvent.setup().click(screen.getByRole("button", { name: "Request API keys" }));

    expect(await screen.findByText("Request failed: cross-origin request forbidden")).toBeInTheDocument();
    expect(screen.getByTestId("user")).toHaveTextContent(userFixture.username);
    expect(requests).toBe(1);
  });
});
