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

describe("LoginForm", () => {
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
});
