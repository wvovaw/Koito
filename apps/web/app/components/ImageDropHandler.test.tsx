import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { replaceImage } from "api/api";
import { beforeEach, describe, expect, it, vi } from "vitest";

import ImageDropHandler from "./ImageDropHandler";

vi.mock("api/api", () => ({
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

function okResponse() {
  return new Response(null, { status: 204 });
}

describe("ImageDropHandler", () => {
  beforeEach(() => {
    window.history.replaceState({}, "", "/");
  });

  it.each([
    ["album", 42],
    ["artist", 7],
  ] as const)("uploads a dropped image to %s/%i regardless of the URL", async (itemType, id) => {
    window.history.replaceState({}, "", "/track/999/nested");
    replaceImageMock.mockResolvedValue(okResponse());
    const onComplete = vi.fn();

    render(<ImageDropHandler itemType={itemType} id={id} onComplete={onComplete} />);

    const file = imageFile();
    dropFiles([file]);

    await waitFor(() => expect(onComplete).toHaveBeenCalledTimes(1));
    expect(replaceImageMock).toHaveBeenCalledWith(itemType, id, expect.any(FormData));
    const formData = replaceImageMock.mock.calls[0][2];
    const uploaded = formData.get("image") as File;
    expect(uploaded.name).toBe("cover.png");
    expect(uploaded.type).toBe("image/png");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows the API error body and does not complete on non-2xx", async () => {
    replaceImageMock.mockResolvedValue(
      new Response(JSON.stringify({ error: "bad image" }), {
        status: 400,
        headers: { "Content-Type": "application/json" },
      }),
    );
    const onComplete = vi.fn();

    render(<ImageDropHandler itemType="album" id={42} onComplete={onComplete} />);
    dropFiles([imageFile()]);

    expect(await screen.findByRole("alert")).toHaveTextContent("bad image");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("falls back to the HTTP status when the error body is not JSON", async () => {
    replaceImageMock.mockResolvedValue(new Response("<html>oops</html>", { status: 500 }));
    const onComplete = vi.fn();

    render(<ImageDropHandler itemType="album" id={42} onComplete={onComplete} />);
    dropFiles([imageFile()]);

    expect(await screen.findByRole("alert")).toHaveTextContent("Upload failed (HTTP 500)");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("shows a network error and does not complete when the request rejects", async () => {
    replaceImageMock.mockRejectedValue(new Error("network down"));
    const onComplete = vi.fn();

    render(<ImageDropHandler itemType="album" id={42} onComplete={onComplete} />);
    dropFiles([imageFile()]);

    expect(await screen.findByRole("alert")).toHaveTextContent("network down");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("ignores dropped files that are not images", () => {
    const onComplete = vi.fn();

    render(<ImageDropHandler itemType="album" id={42} onComplete={onComplete} />);
    dropFiles([new File(["text"], "notes.txt", { type: "text/plain" })]);

    expect(replaceImageMock).not.toHaveBeenCalled();
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("uses updated props after rerender and removes listeners on unmount", async () => {
    replaceImageMock.mockResolvedValue(okResponse());
    const firstComplete = vi.fn();
    const secondComplete = vi.fn();

    const { rerender, unmount } = render(<ImageDropHandler itemType="album" id={42} onComplete={firstComplete} />);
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
