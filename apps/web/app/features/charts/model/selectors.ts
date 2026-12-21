import type { ImageList, PaginatedAlbumsResponse } from "~/shared/api/client";

export interface PaginatedData<T> extends Omit<PaginatedAlbumsResponse, "items"> {
  items: T[];
}

function isImageList(value: unknown): value is ImageList {
  return typeof value === "object" && value !== null && "small" in value && typeof value.small === "string";
}

export function getFirstItemImage<T>(data: PaginatedData<T>): ImageList | undefined {
  const first: unknown = data.items[0];
  if (!first || typeof first !== "object") return undefined;

  if ("item" in first) {
    const item = first.item;
    if (item && typeof item === "object" && "image" in item && isImageList(item.image)) {
      return item.image;
    }
  }
  if ("track" in first) {
    const track = first.track;
    if (track && typeof track === "object" && "image" in track && isImageList(track.image)) {
      return track.image;
    }
  }
  return undefined;
}
