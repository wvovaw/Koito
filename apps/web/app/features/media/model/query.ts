export type MediaType = "Artist" | "Album" | "Track";

export function parseMediaId(value: string | undefined): number | undefined {
  if (value === undefined) return undefined;
  const id = Number(value);
  return Number.isFinite(id) ? id : undefined;
}

export function mediaPath(type: MediaType, id: number): string {
  return `/${type.toLowerCase()}/${id}`;
}
