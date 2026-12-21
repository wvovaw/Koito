import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { server } from "../../../../test/mocks/server";
import { renderWithRouter } from "../../../../test/render";
import About from "./About";

const context = vi.hoisted(() => ({
  updateAvailable: true,
  currentVersion: "1.2.3",
}));

vi.mock("~/shared/providers/AppProvider", () => ({
  useAppContext: () => context,
}));

beforeEach(() => {
  context.updateAvailable = true;
  context.currentVersion = "1.2.3";
});

describe("About", () => {
  it("shows the current version and a release link when an update is available", async () => {
    server.use(
      http.get("https://api.github.com/repos/wvovaw/Koito/releases/latest", () =>
        HttpResponse.json({
          tag_name: "v1.3.0",
          html_url: "https://github.com/wvovaw/Koito/releases/tag/v1.3.0",
          name: "v1.3.0",
          body: "",
        }),
      ),
    );

    renderWithRouter(() => <About />);

    expect(screen.getByText("Koito 1.2.3")).toBeInTheDocument();
    expect(screen.getByText("Loading...")).toBeInTheDocument();

    const link = await screen.findByRole("link", { name: /Update available/ });
    expect(link).toHaveAttribute("href", "https://github.com/wvovaw/Koito/releases/tag/v1.3.0");
    expect(link).toHaveAttribute("target", "_blank");
    await waitFor(() => expect(screen.queryByText("Loading...")).not.toBeInTheDocument());
  });

  it("hides the update link when no update is available", async () => {
    context.updateAvailable = false;
    server.use(
      http.get("https://api.github.com/repos/wvovaw/Koito/releases/latest", () =>
        HttpResponse.json({
          tag_name: "v1.2.3",
          html_url: "https://github.com/wvovaw/Koito/releases/tag/v1.2.3",
          name: "v1.2.3",
          body: "",
        }),
      ),
    );

    renderWithRouter(() => <About />);

    await waitFor(() => expect(screen.queryByText("Loading...")).not.toBeInTheDocument());
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(screen.getByText("Koito 1.2.3")).toBeInTheDocument();
  });
});
