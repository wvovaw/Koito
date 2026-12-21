import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, describe, expect, it, vi } from "vitest";

import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import ExportModal from "./ExportModal";

describe("ExportModal", () => {
  const originalCreateObjectURL = URL.createObjectURL;
  const originalRevokeObjectURL = URL.revokeObjectURL;

  afterEach(() => {
    URL.createObjectURL = originalCreateObjectURL;
    URL.revokeObjectURL = originalRevokeObjectURL;
  });

  it("downloads koito_export.json from the typed export endpoint", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/export", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json({ version: "1", listens: [] });
      }),
    );
    const createObjectURL = vi.fn(() => "blob:export");
    const revokeObjectURL = vi.fn();
    URL.createObjectURL = createObjectURL;
    URL.revokeObjectURL = revokeObjectURL;
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});

    renderWithProviders(<ExportModal />);
    await userEvent.setup().click(screen.getByRole("button", { name: "Export Data" }));

    await waitFor(() => expect(clickSpy).toHaveBeenCalledTimes(1));
    const clicked = clickSpy.mock.contexts[0] as HTMLAnchorElement;
    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/export"]);
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob));
    expect(clicked.download).toBe("koito_export.json");
    expect(clicked.href).toBe("blob:export");
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:export");
  });

  it("shows the API error message when export fails", async () => {
    server.use(http.get("*/apis/web/v1/export", () => HttpResponse.json({ error: "export failed" }, { status: 500 })));
    const createObjectURL = vi.fn(() => "blob:export");
    URL.createObjectURL = createObjectURL;
    URL.revokeObjectURL = vi.fn();

    renderWithProviders(<ExportModal />);
    await userEvent.setup().click(screen.getByRole("button", { name: "Export Data" }));

    expect(await screen.findByText("export failed")).toBeInTheDocument();
    expect(createObjectURL).not.toHaveBeenCalled();
  });
});
