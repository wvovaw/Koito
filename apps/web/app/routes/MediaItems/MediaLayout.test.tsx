import type { ImageList } from "api/api";

import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import MediaLayout from "./MediaLayout";

const { dropProps } = vi.hoisted(() => ({ dropProps: vi.fn() }));

vi.mock("~/components/ImageDropHandler", () => ({
  default: (props: unknown) => {
    dropProps(props);
    return null;
  },
}));
vi.mock("~/components/ActivityGrid", () => ({ default: () => null }));
vi.mock("~/components/InterestGraph", () => ({ default: () => null }));
vi.mock("~/providers/AppProvider", () => ({ useAppContext: () => ({ user: null }) }));

const image = { xs: "xs.jpg", large: "large.jpg", xl: "xl.jpg" } as ImageList;

function renderLayout(type: "Track" | "Album" | "Artist", id: number, imgItemId: number) {
  return render(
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

function lastDropProps() {
  const props = dropProps.mock.calls.at(-1)?.[0] as {
    itemType: string;
    id: number;
    onComplete: () => void;
  };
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
});
