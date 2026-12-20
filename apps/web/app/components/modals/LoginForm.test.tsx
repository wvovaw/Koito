import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { login } from "api/api";
import { describe, expect, it, vi } from "vitest";

import { reloadPage } from "~/utils/pageReload";

import LoginForm from "./LoginForm";

vi.mock("api/api", () => ({
  login: vi.fn(),
}));

vi.mock("~/utils/pageReload", () => ({
  reloadPage: vi.fn(),
}));

function createDeferred<T>() {
  const deferred = {} as { promise: Promise<T>; resolve: (value: T) => void };
  deferred.promise = new Promise<T>((resolve) => {
    deferred.resolve = resolve;
  });
  return deferred;
}

describe("LoginForm", () => {
  it("keeps the button loading until the login request settles", async () => {
    const pending = createDeferred<Response>();
    vi.mocked(login).mockReturnValue(pending.promise);
    const user = userEvent.setup();

    render(<LoginForm />);

    await user.type(screen.getByPlaceholderText("Username"), "admin");
    await user.type(screen.getByPlaceholderText("Password"), "secret");
    const button = screen.getByRole("button", { name: "Login" });
    await user.click(button);

    expect(button).toBeDisabled();

    pending.resolve(new Response(null, { status: 204 }));

    await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(button).toBeEnabled());
  });

  it("clears loading and shows the error when login rejects", async () => {
    vi.mocked(login).mockRejectedValue(new Error("network down"));
    const user = userEvent.setup();

    render(<LoginForm />);

    await user.type(screen.getByPlaceholderText("Username"), "admin");
    await user.type(screen.getByPlaceholderText("Password"), "secret");
    const button = screen.getByRole("button", { name: "Login" });
    await user.click(button);

    expect(await screen.findByText("network down")).toBeInTheDocument();
    expect(button).toBeEnabled();
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("reloads the page through the wrapper after a successful login", async () => {
    vi.mocked(login).mockResolvedValue(new Response(null, { status: 204 }));
    const user = userEvent.setup();

    render(<LoginForm />);

    await user.type(screen.getByPlaceholderText("Username"), "admin");
    await user.type(screen.getByPlaceholderText("Password"), "secret");
    await user.click(screen.getByRole("button", { name: "Login" }));

    await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1));
    expect(login).toHaveBeenCalledWith("admin", "secret", false);
  });

  it("associates labels with inputs and sends remember=true when checked", async () => {
    vi.mocked(login).mockResolvedValue(new Response(null, { status: 204 }));
    const user = userEvent.setup();

    render(<LoginForm />);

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

    await waitFor(() => expect(login).toHaveBeenCalledWith("admin", "secret", true));
  });
});
