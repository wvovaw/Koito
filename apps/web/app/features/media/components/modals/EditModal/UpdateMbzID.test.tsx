import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import UpdateMbzID from "./UpdateMbzID";

describe("UpdateMbzID", () => {
  it.each([
    ["artist", 7],
    ["album", 5],
    ["track", 20],
  ] as const)("sends the MBID to the %s endpoint and invalidates queries", async (type, id) => {
    const bodies: unknown[] = [];
    server.use(
      http.patch(`*/apis/web/v1/${type}/${id}`, async ({ request }) => {
        bodies.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { queryClient } = renderWithProviders(<UpdateMbzID type={type} id={id} />);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    await user.type(screen.getByLabelText("MusicBrainz ID"), "mbid-123");
    await user.click(screen.getByRole("button", { name: "Submit" }));

    await waitFor(() => expect(bodies).toEqual([{ mbid: "mbid-123" }]));
    expect(await screen.findByText("successfully updated MusicBrainz ID")).toBeInTheDocument();
    expect(invalidateSpy).toHaveBeenCalledWith();
  });

  it("requires a non-empty MusicBrainz ID", async () => {
    let requests = 0;
    server.use(
      http.patch("*/apis/web/v1/artist/7", () => {
        requests += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<UpdateMbzID type="artist" id={7} />);

    await user.click(screen.getByRole("button", { name: "Submit" }));

    expect(await screen.findByText("no input")).toBeInTheDocument();
    expect(requests).toBe(0);
    expect(screen.queryByText("successfully updated MusicBrainz ID")).not.toBeInTheDocument();
  });

  it("disables submit while pending and shows API errors", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.patch("*/apis/web/v1/album/5", async () => {
        await gate;
        return HttpResponse.json({ error: "invalid mbid" }, { status: 400 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<UpdateMbzID type="album" id={5} />);
    const submit = screen.getByRole("button", { name: "Submit" });

    await user.type(screen.getByLabelText("MusicBrainz ID"), "bad");
    await user.click(submit);

    expect(submit).toBeDisabled();
    release?.();

    expect(await screen.findByText("invalid mbid")).toBeInTheDocument();
    await waitFor(() => expect(submit).toBeEnabled());
  });
});
