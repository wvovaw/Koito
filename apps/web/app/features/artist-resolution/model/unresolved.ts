import type { Artist } from "~/shared/api/client";

export type UnresolvedReason = NonNullable<Artist["resolution_reason"]>;
export type UnresolvedReasonFilter = "all" | UnresolvedReason;

export const UNRESOLVED_PAGE_SIZE = 20;

const REASONS: readonly UnresolvedReason[] = ["not_found", "ambiguous", "no_country"];

export const REASON_LABELS: Record<UnresolvedReason, string> = {
  not_found: "Not found",
  ambiguous: "Ambiguous match",
  no_country: "No country",
};

export const REASON_FILTER_OPTIONS: readonly { key: UnresolvedReasonFilter; label: string }[] = [
  { key: "all", label: "All" },
  { key: "not_found", label: REASON_LABELS.not_found },
  { key: "ambiguous", label: REASON_LABELS.ambiguous },
  { key: "no_country", label: REASON_LABELS.no_country },
];

export const REASON_CLASSES: Record<UnresolvedReason, string> = {
  not_found: "bg-error/15 text-error",
  ambiguous: "bg-warning/15 text-warning",
  no_country: "bg-info/15 text-info",
};

const REASON_DETAILS: Record<UnresolvedReason, string> = {
  not_found: "No exact-name match on MusicBrainz.",
  ambiguous: "Multiple MusicBrainz artists match this name.",
  no_country: "MusicBrainz has no country for this artist.",
};

export function parseReasonFilter(value: string | null): UnresolvedReasonFilter {
  return REASONS.find((reason) => reason === value) ?? "all";
}

export function normalizePage(value: string | null): number {
  const page = Number(value);
  return Number.isInteger(page) && page > 0 ? page : 1;
}

export function reasonLabel(reason: UnresolvedReason | undefined): string {
  return reason ? REASON_LABELS[reason] : "Needs review";
}

export function reasonClass(reason: UnresolvedReason | undefined): string {
  return reason ? REASON_CLASSES[reason] : "bg-bg-tertiary text-fg-secondary";
}

export function reasonDetail(artist: Artist): string {
  return artist.resolution_reason
    ? REASON_DETAILS[artist.resolution_reason]
    : "This artist still needs a MusicBrainz ID or country.";
}

export function isValidMbid(value: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);
}

export function formatListenCount(listenCount: number): string {
  return listenCount.toLocaleString("en-US");
}

export function formatArtistCount(count: number): string {
  return `${count} ${count === 1 ? "artist" : "artists"}`;
}

export function artistInitials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
  return `${words[0][0]}${words[1][0]}`.toUpperCase();
}

export function musicBrainzSearchUrl(name: string): string {
  return `https://musicbrainz.org/search?query=${encodeURIComponent(name)}&type=artist&method=indexed`;
}

export function withReasonSearchParams(params: URLSearchParams, reason: UnresolvedReasonFilter): URLSearchParams {
  const next = new URLSearchParams(params);
  if (reason === "all") {
    next.delete("reason");
  } else {
    next.set("reason", reason);
  }
  next.delete("page");
  return next;
}

export function withPageSearchParams(params: URLSearchParams, page: number): URLSearchParams {
  const next = new URLSearchParams(params);
  next.set("page", String(page));
  return next;
}

export function withSearchQueryParams(params: URLSearchParams, search: string): URLSearchParams {
  const next = new URLSearchParams(params);
  if (search) {
    next.set("q", search);
  } else {
    next.delete("q");
  }
  next.delete("page");
  return next;
}

export function clearFilterSearchParams(params: URLSearchParams): URLSearchParams {
  const next = new URLSearchParams(params);
  next.delete("q");
  next.delete("reason");
  next.delete("page");
  return next;
}
