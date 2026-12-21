import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { ThemeProvider } from "~/features/theme";
import { AppProviders } from "~/shared/providers/AppProviders";
import { themes } from "~/shared/styles/themes";

import { server } from "../../../../test/mocks/server";
import { createTestQueryClient } from "../../../../test/render";
import SettingsModal from "./SettingsModal";

function SettingsHarness() {
  const [open, setOpen] = useState(true);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Open settings
      </button>
      <SettingsModal open={open} setOpen={setOpen} />
    </>
  );
}

function renderSettings() {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([{ path: "/", Component: SettingsHarness }]);
  return render(
    <AppProviders queryClient={queryClient}>
      <ThemeProvider>
        <Stub initialEntries={["/"]} />
      </ThemeProvider>
    </AppProviders>,
  );
}

describe("SettingsModal", () => {
  it("loads config and user, switches themes, and resets to the configured default", async () => {
    server.use(http.get("*/apis/web/v1/config", () => HttpResponse.json({ default_theme: "midnight" })));

    renderSettings();

    expect(await screen.findByRole("tab", { name: "Appearance" })).toHaveAttribute("data-state", "active");
    expect(screen.getByRole("tab", { name: "Account" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "API Keys" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Export" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "About" })).toBeInTheDocument();
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "midnight"));
    expect(localStorage.getItem("bgcolor")).toBe(themes.midnight.bg);

    const user = userEvent.setup();
    await user.click(screen.getByText("Varia"));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "varia"));
    expect(localStorage.getItem("theme")).toBe("varia");
    expect(localStorage.getItem("bgcolor")).toBe(themes.varia.bg);

    await user.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "midnight"));
    expect(localStorage.getItem("theme")).toBeNull();
    expect(localStorage.getItem("bgcolor")).toBe(themes.midnight.bg);

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("tab", { name: "Appearance" })).not.toBeInTheDocument());
  });

  it("restores a stored theme and applies and clears a custom theme", async () => {
    localStorage.setItem("theme", "wine");
    renderSettings();

    await screen.findByRole("tab", { name: "Appearance" });
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "wine"));
    expect(localStorage.getItem("bgcolor")).toBe(themes.wine.bg);

    const customTheme = { ...themes.yuu, bg: "#010203", fg: "#fefefe" };
    fireEvent.change(screen.getByRole("textbox"), { target: { value: JSON.stringify(customTheme) } });
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Submit" }));

    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "custom"));
    expect(JSON.parse(localStorage.getItem("custom-theme") ?? "null")).toEqual(customTheme);
    expect(localStorage.getItem("theme")).toBe("custom");
    expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("#010203");
    expect(localStorage.getItem("bgcolor")).toBe("#010203");

    await user.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "yuu"));
    expect(localStorage.getItem("theme")).toBeNull();
    expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("");
    expect(localStorage.getItem("bgcolor")).toBe(themes.yuu.bg);
  });

  it("loads and creates API keys on the API Keys tab for a logged-in user", async () => {
    const keys = [{ id: 1, label: "ci-key", user_id: 1, created_at: "2026-01-02T03:04:05Z" }];
    const createdBodies: unknown[] = [];
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json(keys)),
      http.post("*/apis/web/v1/user/apikeys", async ({ request }) => {
        const body = (await request.json()) as { label: string };
        createdBodies.push(body);
        const created = {
          id: 2,
          key: "koito_new_secret",
          label: body.label,
          user_id: 1,
          created_at: "2026-01-03T00:00:00Z",
        };
        keys.push({ id: created.id, label: created.label, user_id: created.user_id, created_at: created.created_at });
        return HttpResponse.json(created);
      }),
    );

    renderSettings();

    const user = userEvent.setup();
    await user.click(await screen.findByRole("tab", { name: "API Keys" }));
    expect(await screen.findByText("ci-key")).toBeInTheDocument();

    await user.type(screen.getByRole("textbox", { name: "New API key label" }), "automation");
    await user.click(screen.getByRole("button", { name: "Create" }));

    expect(await screen.findByText("koito_new_secret")).toBeInTheDocument();
    expect(screen.getByText(/Copy this API key now/)).toBeInTheDocument();
    expect(createdBodies).toEqual([{ label: "automation" }]);
    expect(await screen.findByText("automation")).toBeInTheDocument();
  });

  it("hides admin tabs and shows the login form when logged out", async () => {
    server.use(http.get("*/apis/web/v1/user", () => HttpResponse.json({ error: "unauthorized" }, { status: 401 })));

    renderSettings();

    const accountTab = await screen.findByRole("tab", { name: "Account" });
    expect(screen.queryByRole("tab", { name: "API Keys" })).not.toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: "Export" })).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(accountTab);
    expect(await screen.findByRole("heading", { name: "Log In" })).toBeInTheDocument();
    expect(screen.getByLabelText("Username")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
  });

  it("shows account controls and export for a logged-in user", async () => {
    renderSettings();

    const user = userEvent.setup();
    await user.click(await screen.findByRole("tab", { name: "Account" }));

    expect(await screen.findByRole("heading", { name: "Account" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Update User" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Logout" })).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Export" }));

    expect(screen.getByRole("heading", { name: "Export" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Export Data" })).toBeInTheDocument();
  });

  it("forgets the one-time API key after closing and reopening settings", async () => {
    const rawKey = "one_time_secret_key";
    const keys = [{ id: 1, label: "ci-key", user_id: 1, created_at: "2026-01-02T03:04:05Z" }];
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json(keys)),
      http.post("*/apis/web/v1/user/apikeys", async ({ request }) => {
        const body = (await request.json()) as { label: string };
        const created = {
          id: 2,
          key: rawKey,
          label: body.label,
          user_id: 1,
          created_at: "2026-01-03T00:00:00Z",
        };
        keys.push({ id: created.id, label: created.label, user_id: created.user_id, created_at: created.created_at });
        return HttpResponse.json(created);
      }),
    );

    renderSettings();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("tab", { name: "API Keys" }));
    expect(await screen.findByText("ci-key")).toBeInTheDocument();
    await user.type(screen.getByRole("textbox", { name: "New API key label" }), "automation");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(await screen.findByText(rawKey)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());

    await user.click(screen.getByRole("button", { name: "Open settings" }));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: "API Keys" }));
    expect(await screen.findByText("automation")).toBeInTheDocument();
    expect(screen.queryByText(rawKey)).not.toBeInTheDocument();
  });
});
