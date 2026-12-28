import { ApiError, type Artist, type ArtistResolutionCandidate, type SimpleArtist } from "~/shared/api/client";

export type UnresolvedReason = NonNullable<Artist["resolution_reason"]>;
export type UnresolvedReasonFilter = "all" | UnresolvedReason;
export type ConflictMergeDirection = "current-into-existing" | "existing-into-current";

export const UNRESOLVED_PAGE_SIZE = 20;

interface ReasonConfig {
  label: string;
  className: string;
  detail: string;
}

const REASON_CONFIG: Record<UnresolvedReason, ReasonConfig> = {
  not_found: {
    label: "Not found",
    className: "bg-error/15 text-error",
    detail: "No exact-name match on MusicBrainz.",
  },
  ambiguous: {
    label: "Ambiguous match",
    className: "bg-warning/15 text-warning",
    detail:
      "MusicBrainz has more than one possible match, or the matching artist is already assigned to another artist. Choose the right candidate below or paste its MusicBrainz ID manually.",
  },
  no_country: {
    label: "No country",
    className: "bg-info/15 text-info",
    detail: "MusicBrainz has no country for this artist.",
  },
};

const REASONS = Object.keys(REASON_CONFIG) as UnresolvedReason[];

const REASON_LABELS = Object.fromEntries(
  Object.entries(REASON_CONFIG).map(([reason, config]) => [reason, config.label]),
) as Record<UnresolvedReason, string>;

const REASON_CLASSES = Object.fromEntries(
  Object.entries(REASON_CONFIG).map(([reason, config]) => [reason, config.className]),
) as Record<UnresolvedReason, string>;

export const REASON_FILTER_OPTIONS: readonly { key: UnresolvedReasonFilter; label: string }[] = [
  { key: "all", label: "All" },
  ...REASONS.map((reason) => ({ key: reason, label: REASON_LABELS[reason] })),
];

export function parseReasonFilter(value: string | null): UnresolvedReasonFilter {
  return REASONS.find((reason) => reason === value) ?? "all";
}

export function normalizePage(value: string | null): number {
  const page = Number(value);
  return Number.isInteger(page) && page > 0 ? page : 1;
}

function isSimpleArtist(value: unknown): value is SimpleArtist {
  if (typeof value !== "object" || value === null) return false;
  const artist = value as Partial<SimpleArtist>;
  return typeof artist.id === "number" && typeof artist.name === "string" && artist.name.trim() !== "";
}

export function parseArtistMbidConflict(error: unknown): SimpleArtist | null {
  if (!(error instanceof ApiError) || error.status !== 409) return null;
  const body = error.body as { existing_artist?: unknown } | null | undefined;
  const existing = body?.existing_artist;
  if (!isSimpleArtist(existing)) return null;
  return { id: existing.id, name: existing.name };
}

export function reasonLabel(artist: Artist): string {
  if (artist.resolution_reason) return REASON_LABELS[artist.resolution_reason];
  if (artist.resolution_status === "pending") return "Pending";
  return "Needs review";
}

export function reasonClass(artist: Artist): string {
  if (artist.resolution_reason) return REASON_CLASSES[artist.resolution_reason];
  return "bg-bg-tertiary text-fg-secondary";
}

export function reasonDetail(artist: Artist): string {
  if (artist.resolution_reason) return REASON_CONFIG[artist.resolution_reason].detail;
  if (artist.resolution_status === "pending") {
    if (artist.musicbrainz_id) {
      return "MusicBrainz ID saved; waiting for the background lookup to fetch this artist's country.";
    }
    if (artist.country) {
      return "Country is set; waiting for the background lookup to find this artist's MusicBrainz ID.";
    }
    return "Waiting for the background lookup to search MusicBrainz for this artist.";
  }
  return "This artist still needs a MusicBrainz ID or country.";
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

export function countryFlag(code: string): string {
  if (!/^[A-Za-z]{2}$/.test(code)) return "";
  return String.fromCodePoint(
    ...code
      .toUpperCase()
      .split("")
      .map((char) => 127397 + char.charCodeAt(0)),
  );
}

export function candidateYears(candidate: ArtistResolutionCandidate): string {
  if (!candidate.begin_date && !candidate.end_date) return candidate.ended ? "Ended" : "Years unknown";
  if (candidate.begin_date && candidate.end_date) return `${candidate.begin_date}–${candidate.end_date}`;
  if (candidate.begin_date) return `${candidate.begin_date}–`;
  return `–${candidate.end_date}`;
}

export function formatCandidateAliases(aliases: string[], limit = 2): string {
  const shown = aliases.slice(0, limit).join(", ");
  const extra = aliases.length - limit;
  return extra > 0 ? `${shown} +${extra} more` : shown;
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
