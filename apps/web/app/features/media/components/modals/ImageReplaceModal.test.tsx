import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { replaceImage } from "~/shared/api/operations";
import { reloadPage } from "~/shared/lib/pageReload";

import { createTestQueryClient } from "../../../../../test/render";
import ImageReplaceModal from "./ImageReplaceModal";

vi.mock("~/shared/api/operations", () => ({
  replaceImage: vi.fn(),
}));

vi.mock("~/shared/lib/pageReload", () => ({
  reloadPage: vi.fn(),
}));

function renderImageReplaceModal(props: { type?: string; id?: number; musicbrainzId?: string | null } = {}) {
  let loaderCalls = 0;
  const setOpen = vi.fn();
  const queryClient = createTestQueryClient();

  function Host() {
    return (
      <ImageReplaceModal
        type={props.type ?? "Album"}
        id={props.id ?? 5}
        musicbrainzId={props.musicbrainzId}
        open={true}
        setOpen={setOpen}
      />
    );
  }

  const Stub = createRoutesStub([
    {
      path: "/",
      Component: Host,
      loader: () => {
        loaderCalls += 1;
        return null;
      },
    },
  ]);

  const result = render(
    <QueryClientProvider client={queryClient}>
      <Stub initialEntries={["/"]} />
    </QueryClientProvider>,
  );

  return { ...result, queryClient, setOpen, loaderCalls: () => loaderCalls };
}

beforeEach(() => {
  vi.mocked(replaceImage).mockReset();
  vi.mocked(reloadPage).mockClear();
});

describe("ImageReplaceModal", () => {
  it("revalidates the route and invalidates queries instead of reloading the page", async () => {
    vi.mocked(replaceImage).mockResolvedValue({ success: true, image: "image-id" });
    const { queryClient, setOpen, loaderCalls } = renderImageReplaceModal();

    const input = await screen.findByLabelText("Image URL");
    expect(loaderCalls()).toBe(1);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();

    await user.type(input, "https://example.com/cover.png");
    await user.click(screen.getByRole("button", { name: "Submit" }));

    await waitFor(() => expect(replaceImage).toHaveBeenCalledWith("album", 5, expect.any(FormData)));
    await waitFor(() => expect(loaderCalls()).toBe(2));
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
    expect(input).toHaveValue("");
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("submits the suggested cover art URL for an album with a MusicBrainz ID", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.mocked(replaceImage).mockImplementation(async () => {
      await gate;
      return { success: true, image: "image-id" };
    });
    const user = userEvent.setup();
    const { setOpen } = renderImageReplaceModal({ type: "Album", id: 5, musicbrainzId: "mbid-1" });

    expect(await screen.findByLabelText("Image URL")).toHaveValue("");
    expect(screen.queryByRole("button", { name: "Submit" })).not.toBeInTheDocument();
    const suggested = screen.getByRole("button", { name: "Use suggested image" });
    await user.click(suggested);

    expect(suggested).toBeDisabled();
    await waitFor(() => expect(replaceImage).toHaveBeenCalledWith("album", 5, expect.any(FormData)));
    const formData = vi.mocked(replaceImage).mock.calls[0][2];
    expect(formData.get("image_url")).toBe("https://coverartarchive.org/release/mbid-1/front");
    release?.();
    await waitFor(() => expect(setOpen).toHaveBeenCalledWith(false));
  });

  it("disables submit while replacing and shows API errors without closing", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.mocked(replaceImage).mockImplementation(async () => {
      await gate;
      throw new Error("bad image url");
    });
    const user = userEvent.setup();
    const { setOpen } = renderImageReplaceModal({ type: "Album", id: 5 });

    const input = await screen.findByLabelText("Image URL");
    expect(screen.queryByRole("button", { name: "Use suggested image" })).not.toBeInTheDocument();
    await user.type(input, "https://example.com/missing.png");
    const submit = screen.getByRole("button", { name: "Submit" });
    await user.click(submit);

    expect(submit).toBeDisabled();
    release?.();

    expect(await screen.findByText("bad image url")).toBeInTheDocument();
    expect(setOpen).not.toHaveBeenCalled();
    expect(input).toHaveValue("https://example.com/missing.png");
    await waitFor(() => expect(submit).toBeEnabled());
  });
});
