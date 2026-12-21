import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { reloadPage } from "~/shared/lib/pageReload";

import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import LoginForm from "./LoginForm";

vi.mock("~/shared/lib/pageReload", () => ({
  reloadPage: vi.fn(),
}));

beforeEach(() => {
  vi.mocked(reloadPage).mockClear();
});

describe("LoginForm", () => {
  it("keeps the button loading until the login request settles", async () => {
    let releaseLogin: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      releaseLogin = resolve;
    });
    server.use(
      http.post("*/apis/web/v1/login", async () => {
        await gate;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();

    renderWithProviders(<LoginForm />);

    await user.type(screen.getByPlaceholderText("Username"), "admin");
    await user.type(screen.getByPlaceholderText("Password"), "secret");
    const button = screen.getByRole("button", { name: "Login" });
    await user.click(button);

    expect(button).toBeDisabled();

    releaseLogin?.();

    await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(button).toBeEnabled());
  });

  it("clears loading and shows the error when login fails", async () => {
    server.use(
      http.post("*/apis/web/v1/login", () => HttpResponse.json({ error: "invalid credentials" }, { status: 401 })),
    );
    const user = userEvent.setup();

    renderWithProviders(<LoginForm />);

    await user.type(screen.getByPlaceholderText("Username"), "admin");
    await user.type(screen.getByPlaceholderText("Password"), "secret");
    const button = screen.getByRole("button", { name: "Login" });
    await user.click(button);

    expect(await screen.findByText("invalid credentials")).toBeInTheDocument();
    expect(button).toBeEnabled();
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("reloads the page through the wrapper after a successful login", async () => {
    const bodies: unknown[] = [];
    server.use(
      http.post("*/apis/web/v1/login", async ({ request }) => {
        bodies.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();

    renderWithProviders(<LoginForm />);

    await user.type(screen.getByPlaceholderText("Username"), "admin");
    await user.type(screen.getByPlaceholderText("Password"), "secret");
    await user.click(screen.getByRole("button", { name: "Login" }));

    await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1));
    expect(bodies).toEqual([{ username: "admin", password: "secret", remember_me: false }]);
  });

  it("submits the controlled form with Enter", async () => {
    const bodies: unknown[] = [];
    server.use(
      http.post("*/apis/web/v1/login", async ({ request }) => {
        bodies.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();

    renderWithProviders(<LoginForm />);

    const username = screen.getByLabelText("Username");
    const password = screen.getByLabelText("Password");
    await user.type(username, "admin");
    await user.type(password, "secret");
    expect(username).toHaveValue("admin");
    expect(password).toHaveValue("secret");
    await user.keyboard("{Enter}");

    await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1));
    expect(bodies).toEqual([{ username: "admin", password: "secret", remember_me: false }]);
  });

  it("associates labels with inputs and sends remember=true when checked", async () => {
    const bodies: unknown[] = [];
    server.use(
      http.post("*/apis/web/v1/login", async ({ request }) => {
        bodies.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();

    renderWithProviders(<LoginForm />);

    const username = screen.getByLabelText("Username");
    const password = screen.getByLabelText("Password");
    const remember = screen.getByLabelText("Remember me");
    expect(remember).toHaveAttribute("type", "checkbox");
    expect(remember).toHaveAttribute("id", "koito-remember");

    await user.type(username, "admin");
    await user.type(password, "secret");
    await user.click(remember);
    expect(remember).toBeChecked();
    await user.click(screen.getByRole("button", { name: "Login" }));

    await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1));
    expect(bodies).toEqual([{ username: "admin", password: "secret", remember_me: true }]);
  });

  it("requires both fields and does not submit when they are empty", async () => {
    let requests = 0;
    server.use(
      http.post("*/apis/web/v1/login", () => {
        requests += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();

    renderWithProviders(<LoginForm />);

    const submit = screen.getByRole("button", { name: "Login" });
    await user.click(submit);
    expect(screen.queryByText("username and password are required")).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("Username"), "admin");
    await user.click(submit);
    expect(await screen.findByText("username and password are required")).toBeInTheDocument();
    expect(requests).toBe(0);
    expect(reloadPage).not.toHaveBeenCalled();
  });
});
