import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "~/shared/api/client";
import { replaceImage } from "~/shared/api/operations";

import { renderWithProviders } from "../../../../test/render";
import ImageDropHandler from "./ImageDropHandler";

vi.mock("~/shared/api/operations", () => ({
  replaceImage: vi.fn(),
}));

const replaceImageMock = vi.mocked(replaceImage);

function imageFile(name = "cover.png", type = "image/png") {
  return new File(["image-bytes"], name, { type });
}

function dropFiles(files: File[]) {
  const event = new Event("drop", { bubbles: true, cancelable: true });
  Object.defineProperty(event, "dataTransfer", { value: { files } });
  fireEvent(window, event);
}

function renderDropHandler(itemType: "artist" | "album", id: number, onComplete: () => void) {
  return renderWithProviders(<ImageDropHandler itemType={itemType} id={id} onComplete={onComplete} />);
}

describe("ImageDropHandler", () => {
  beforeEach(() => {
    window.history.replaceState({}, "", "/");
    replaceImageMock.mockReset();
  });

  it.each([
    ["album", 42],
    ["artist", 7],
  ] as const)("uploads a dropped image to %s/%i regardless of the URL", async (itemType, id) => {
    window.history.replaceState({}, "", "/track/999/nested");
    replaceImageMock.mockResolvedValue({ success: true, image: "image-id" });
    const onComplete = vi.fn();

    renderDropHandler(itemType, id, onComplete);

    const file = imageFile();
    dropFiles([file]);

    await waitFor(() => expect(onComplete).toHaveBeenCalledTimes(1));
    expect(replaceImageMock).toHaveBeenCalledWith(itemType, id, expect.any(FormData));
    const formData = replaceImageMock.mock.calls[0][2];
    const uploaded = formData.get("image");
    expect(uploaded).toBeInstanceOf(File);
    if (!(uploaded instanceof File)) throw new Error("Expected uploaded file");
    expect(uploaded.name).toBe("cover.png");
    expect(uploaded.type).toBe("image/png");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows the API error and does not complete on non-2xx", async () => {
    replaceImageMock.mockRejectedValue(new ApiError("bad image", { status: 400, body: { error: "bad image" } }));
    const onComplete = vi.fn();

    renderDropHandler("album", 42, onComplete);
    dropFiles([imageFile()]);

    expect(await screen.findByRole("alert")).toHaveTextContent("bad image");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("falls back to the HTTP status when the error body is not JSON", async () => {
    replaceImageMock.mockRejectedValue(new ApiError("<html>oops</html>", { status: 500, body: "<html>oops</html>" }));
    const onComplete = vi.fn();

    renderDropHandler("album", 42, onComplete);
    dropFiles([imageFile()]);

    expect(await screen.findByRole("alert")).toHaveTextContent("Upload failed (HTTP 500)");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("shows a network error and does not complete when the request rejects", async () => {
    replaceImageMock.mockRejectedValue(new ApiError("network down", { status: 0 }));
    const onComplete = vi.fn();

    renderDropHandler("album", 42, onComplete);
    dropFiles([imageFile()]);

    expect(await screen.findByRole("alert")).toHaveTextContent("network down");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("clears a previous error after a later successful drop", async () => {
    replaceImageMock
      .mockRejectedValueOnce(new ApiError("bad image", { status: 400, body: { error: "bad image" } }))
      .mockResolvedValueOnce({ success: true, image: "image-id" });
    const onComplete = vi.fn();

    renderDropHandler("album", 42, onComplete);
    dropFiles([imageFile()]);
    expect(await screen.findByRole("alert")).toHaveTextContent("bad image");

    dropFiles([imageFile("cover-2.png")]);
    await waitFor(() => expect(onComplete).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("ignores dropped files that are not images", () => {
    const onComplete = vi.fn();

    renderDropHandler("album", 42, onComplete);
    dropFiles([new File(["text"], "notes.txt", { type: "text/plain" })]);

    expect(replaceImageMock).not.toHaveBeenCalled();
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("uses updated props after rerender and removes listeners on unmount", async () => {
    replaceImageMock.mockResolvedValue({ success: true, image: "image-id" });
    const firstComplete = vi.fn();
    const secondComplete = vi.fn();

    const { rerender, unmount } = renderDropHandler("album", 42, firstComplete);
    rerender(<ImageDropHandler itemType="artist" id={7} onComplete={secondComplete} />);

    dropFiles([imageFile()]);
    await waitFor(() => expect(secondComplete).toHaveBeenCalledTimes(1));
    expect(replaceImageMock).toHaveBeenCalledWith("artist", 7, expect.any(FormData));
    expect(firstComplete).not.toHaveBeenCalled();

    unmount();
    dropFiles([imageFile()]);
    await Promise.resolve();
    expect(replaceImageMock).toHaveBeenCalledTimes(1);
  });
});
