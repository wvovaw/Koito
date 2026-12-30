import type { DedupCandidate, DedupLevel, MockRelease, TrackStatus } from "./prototypeData";

export interface MergeSummary {
  selectedCount: number;
  removedReleases: number;
  transferredListens: number;
  droppedDuplicates: number;
  matchedTracks: number;
  unmatchedTracks: number;
  bonusTracks: number;
}

export function pluralRu(value: number, one: string, few: string, many: string): string {
  const absolute = Math.abs(value);
  const mod100 = absolute % 100;
  const mod10 = absolute % 10;
  if (mod100 >= 11 && mod100 <= 14) return many;
  if (mod10 === 1) return one;
  if (mod10 >= 2 && mod10 <= 4) return few;
  return many;
}

export function pluralCount(value: number, one: string, few: string, many: string): string {
  return `${value} ${pluralRu(value, one, few, many)}`;
}

export function isRecommended(candidate: DedupCandidate): boolean {
  if (candidate.level !== "A" && candidate.level !== "B") return false;
  return !candidate.warnings.some((warning) => warning.blocksAutoSelect);
}

export function defaultSelectedIds(candidates: DedupCandidate[]): Set<string> {
  return new Set(candidates.filter(isRecommended).map((candidate) => candidate.id));
}

export function survivorOf(candidate: DedupCandidate): MockRelease {
  return candidate.releases.find((release) => release.id === candidate.survivorId) ?? candidate.releases[0];
}

export function removedReleasesOf(candidate: DedupCandidate): MockRelease[] {
  return candidate.releases.filter((release) => release.id !== candidate.survivorId);
}

export function removedReleaseCount(candidate: DedupCandidate): number {
  return removedReleasesOf(candidate).length;
}

export function transferredListensOf(candidate: DedupCandidate): number {
  return removedReleasesOf(candidate).reduce(
    (total, release) => total + Math.max(0, release.listens - release.conflicts),
    0,
  );
}

export function droppedDuplicatesOf(candidate: DedupCandidate): number {
  return removedReleasesOf(candidate).reduce((total, release) => total + release.conflicts, 0);
}

export function totalListensOf(candidate: DedupCandidate): number {
  return candidate.releases.reduce((total, release) => total + release.listens, 0);
}

export function releaseById(candidate: DedupCandidate, releaseId: number): MockRelease | undefined {
  return candidate.releases.find((release) => release.id === releaseId);
}

export function shortMbid(mbid: string | null): string {
  return mbid ? `${mbid.slice(0, 8)}…` : "нет";
}

export function summarize(candidates: DedupCandidate[], selected: Set<string>): MergeSummary {
  const picked = candidates.filter((candidate) => selected.has(candidate.id));
  return {
    selectedCount: picked.length,
    removedReleases: picked.reduce((total, candidate) => total + removedReleaseCount(candidate), 0),
    transferredListens: picked.reduce((total, candidate) => total + transferredListensOf(candidate), 0),
    droppedDuplicates: picked.reduce((total, candidate) => total + droppedDuplicatesOf(candidate), 0),
    matchedTracks: picked.reduce((total, candidate) => total + candidate.matchedTracks, 0),
    unmatchedTracks: picked.reduce((total, candidate) => total + candidate.unmatchedTracks, 0),
    bonusTracks: picked.reduce((total, candidate) => total + candidate.bonusTracks, 0),
  };
}

export function summarySentence(summary: MergeSummary): string {
  if (summary.selectedCount === 0) {
    return "Ничего не выбрано — отметьте дубли, чтобы увидеть итог слияния.";
  }
  const removed = pluralCount(summary.removedReleases, "релиз", "релиза", "релизов");
  const transferred = pluralCount(summary.transferredListens, "прослушивание", "прослушивания", "прослушиваний");
  const dropped = pluralCount(summary.droppedDuplicates, "дубль", "дубля", "дублей");
  return `Будет удалено ${removed}, перенесено ${transferred}, отброшено ${dropped}.`;
}

export function trackStatusLabel(status: TrackStatus): string {
  switch (status) {
    case "matched":
      return "совпал";
    case "fuzzy":
      return "транслит";
    case "unmatched":
      return "не сопоставлен";
    case "duplicate":
      return "дубль";
  }
}

export function trackStatusClass(status: TrackStatus): string {
  switch (status) {
    case "matched":
      return "border-success/50 bg-success/10 text-success";
    case "fuzzy":
      return "border-info/50 bg-info/10 text-info";
    case "unmatched":
      return "border-warning/55 bg-warning/10 text-warning";
    case "duplicate":
      return "border-warning/55 bg-warning/10 text-warning";
  }
}

export function levelTextClass(level: DedupLevel): string {
  switch (level) {
    case "A":
      return "text-success";
    case "B":
      return "text-info";
    case "C":
      return "text-warning";
    case "D":
      return "text-error";
  }
}

export function levelBorderClass(level: DedupLevel): string {
  switch (level) {
    case "A":
      return "border-success/50 bg-success/10 text-success";
    case "B":
      return "border-info/50 bg-info/10 text-info";
    case "C":
      return "border-warning/50 bg-warning/10 text-warning";
    case "D":
      return "border-error/50 bg-error/10 text-error";
  }
}
