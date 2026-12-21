import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ImageList } from "~/shared/api/client";

import { renderWithProviders } from "../../../../test/render";
import MediaLayout from "./MediaLayout";

interface DropHandlerProps {
  itemType: string;
  id: number;
  onComplete: () => void;
}

const { dropProps, revalidate, mockState } = vi.hoisted(() => ({
  dropProps: vi.fn<(props: DropHandlerProps) => void>(),
  revalidate: vi.fn(),
  mockState: {
    user: { id: 1, username: "admin", role: "admin" } as { id: number; username: string; role: string } | null,
  },
}));

vi.mock("react-router", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router")>();
  return { ...actual, useRevalidator: () => ({ state: "idle", revalidate }), useNavigate: () => vi.fn() };
});
vi.mock("./ImageDropHandler", () => ({
  default: (props: DropHandlerProps) => {
    dropProps(props);
    return null;
  },
}));
vi.mock("~/features/listens/components/ActivityGrid", () => ({ default: () => null }));
vi.mock("./InterestGraph", () => ({ default: () => null }));
vi.mock("~/shared/providers/AppProvider", () => ({ useAppContext: () => ({ user: mockState.user }) }));

beforeEach(() => {
  mockState.user = { id: 1, username: "admin", role: "admin" };
  dropProps.mockClear();
});

const image: ImageList = {
  xs: "xs.jpg",
  small: "small.jpg",
  medium: "medium.jpg",
  large: "large.jpg",
  xl: "xl.jpg",
};

function renderLayout(type: "Track" | "Album" | "Artist", id: number, imgItemId: number) {
  return renderWithProviders(
    <MediaLayout
      type={type}
      title="Item"
      img={image}
      id={id}
      rank={0}
      musicbrainzId=""
      listenCount={0}
      timeListened={0}
      firstListen={0}
      imgItemId={imgItemId}
      mergeFunc={vi.fn()}
      mergeCleanerFunc={vi.fn()}
      subContent={null}
    >
      <div />
    </MediaLayout>,
  );
}

function lastDropProps(): DropHandlerProps {
  const props = dropProps.mock.calls.at(-1)?.[0];
  if (!props) throw new Error("ImageDropHandler was not rendered");
  return props;
}

describe("MediaLayout image drop target", () => {
  it.each([
    ["Artist", 11, 11, "artist"],
    ["Album", 22, 22, "album"],
    ["Track", 33, 44, "album"],
  ] as const)("maps %s to itemType %s with image item id", (type, id, imgItemId, itemType) => {
    renderLayout(type, id, imgItemId);
    const props = lastDropProps();
    expect(props.itemType).toBe(itemType);
    expect(props.id).toBe(imgItemId);
    expect(typeof props.onComplete).toBe("function");
  });

  it("keeps onComplete stable across rerenders", () => {
    const { rerender } = renderLayout("Track", 33, 44);
    const first = lastDropProps().onComplete;

    rerender(
      <MediaLayout
        type="Track"
        title="Other"
        img={image}
        id={33}
        rank={0}
        musicbrainzId=""
        listenCount={0}
        timeListened={0}
        firstListen={0}
        imgItemId={44}
        mergeFunc={vi.fn()}
        mergeCleanerFunc={vi.fn()}
        subContent={null}
      >
        <div />
      </MediaLayout>,
    );

    expect(lastDropProps().onComplete).toBe(first);
  });

  it("revalidates loaders and invalidates queries when an image drop completes", () => {
    const { queryClient } = renderLayout("Album", 22, 22);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    lastDropProps().onComplete();

    expect(revalidate).toHaveBeenCalledTimes(1);
    expect(invalidateSpy).toHaveBeenCalledWith();
  });

  it("does not mount drop handling or edit actions for guests", () => {
    mockState.user = null;
    renderLayout("Album", 22, 22);

    expect(dropProps).not.toHaveBeenCalled();
    expect(screen.queryByRole("button", { name: "Edit Item" })).not.toBeInTheDocument();
  });
});
