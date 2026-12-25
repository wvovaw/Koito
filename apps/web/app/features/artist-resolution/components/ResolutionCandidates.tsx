import type { ReactNode } from "react";

import { useQuery } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";

import type { ArtistResolutionCandidate } from "~/shared/api/client";

import MbzIcon from "~/components/icons/MbzIcon";
import { countryName } from "~/shared/lib/countryName";
import { Card } from "~/shared/ui/Card";
import { Skeleton } from "~/shared/ui/Skeleton";

import { artistResolutionCandidatesQueryOptions } from "../api/queries";
import { artistInitials, candidateYears, countryFlag, formatCandidateAliases } from "../model/unresolved";

const AVATAR_TINTS = [
  "bg-primary/15 text-primary",
  "bg-info/15 text-info",
  "bg-warning/15 text-warning",
  "bg-success/15 text-success",
  "bg-accent/15 text-accent",
];

const SKELETON_KEYS = ["candidate-skeleton-1", "candidate-skeleton-2"];

function candidateLocation(candidate: ArtistResolutionCandidate): string {
  if (!candidate.country) return "No country on MusicBrainz";
  const name = countryName(candidate.country);
  const flag = countryFlag(candidate.country);
  return candidate.area && candidate.area !== name ? `${flag} ${name} · ${candidate.area}` : `${flag} ${name}`;
}

function candidateMeta(candidate: ArtistResolutionCandidate): string {
  return `${candidateLocation(candidate)} · ${candidateYears(candidate)}`;
}

function CandidateAvatar({ name, index }: { name: string; index: number }) {
  return (
    <div
      aria-hidden="true"
      className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-base border border-border font-display text-base font-semibold ${
        AVATAR_TINTS[index % AVATAR_TINTS.length]
      }`}
    >
      {artistInitials(name)}
    </div>
  );
}

function CandidateTypeBadge({ candidate }: { candidate: ArtistResolutionCandidate }) {
  if (!candidate.type && !candidate.gender) return null;
  return (
    <span className="inline-flex items-center rounded-full bg-bg-tertiary px-1.5 py-0.5 text-[10px] font-medium text-fg-secondary">
      {[candidate.type, candidate.gender].filter(Boolean).join(" · ")}
    </span>
  );
}

interface CandidateCardProps {
  candidate: ArtistResolutionCandidate;
  index: number;
  saving: boolean;
  isSaving: boolean;
  onUse: (mbid: string) => void;
}

function CandidateCard({ candidate, index, saving, isSaving, onUse }: CandidateCardProps) {
  return (
    <li
      className={`flex flex-wrap items-start gap-2.5 rounded-md border p-2.5 transition-colors sm:flex-nowrap ${
        isSaving ? "border-primary/60 bg-primary/5" : "border-border bg-bg-secondary"
      }`}
    >
      <CandidateAvatar name={candidate.name} index={index} />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="font-display text-sm font-semibold">{candidate.name}</span>
          <CandidateTypeBadge candidate={candidate} />
        </div>
        <p className="text-xs font-medium text-fg">{candidate.disambiguation || "No disambiguation"}</p>
        <p className="text-[11px] leading-snug text-fg-tertiary">{candidateMeta(candidate)}</p>
        {candidate.aliases.length > 0 && (
          <p className="text-[11px] leading-snug text-fg-tertiary">
            Also known as: {formatCandidateAliases(candidate.aliases)}
          </p>
        )}
        <p className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10px] text-fg-tertiary">
          <span>MBZ score {candidate.score}</span>
          <span className="font-mono">{candidate.musicbrainz_id.slice(0, 8)}…</span>
        </p>
      </div>
      <div className="flex w-full flex-row items-center justify-between gap-2 pl-[54px] sm:w-auto sm:flex-col sm:items-stretch sm:pl-0">
        <button
          type="button"
          disabled={saving}
          onClick={() => onUse(candidate.musicbrainz_id)}
          className={`inline-flex h-7 shrink-0 items-center justify-center whitespace-nowrap rounded-md px-2 text-[11px] font-medium transition-colors disabled:opacity-50 ${
            isSaving ? "border border-success/60 bg-success/15 text-success" : "bg-primary text-bg hover:bg-primary-dim"
          }`}
        >
          {isSaving ? "Saving…" : "Use this artist"}
        </button>
        <a
          href={`https://musicbrainz.org/artist/${candidate.musicbrainz_id}`}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 whitespace-nowrap text-[11px] text-fg-secondary hover:text-primary"
        >
          <MbzIcon size={12} />
          Open on MusicBrainz
          <ExternalLink size={11} />
        </a>
      </div>
    </li>
  );
}

function CandidatesMessage({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Card className="flex flex-col gap-0.5 px-3 py-3 text-xs">
      <p className="text-sm font-medium">{title}</p>
      <p className="text-fg-secondary">{children}</p>
    </Card>
  );
}

function CandidateSkeleton() {
  return (
    <div aria-label="Loading MusicBrainz candidates" className="flex flex-col gap-1.5">
      {SKELETON_KEYS.map((key) => (
        <div key={key} className="flex items-start gap-2.5 rounded-md border border-border bg-bg-secondary p-2.5">
          <Skeleton tone="base" className="h-11 w-11 shrink-0" />
          <div className="flex flex-1 flex-col gap-1.5">
            <Skeleton tone="base" className="h-3.5 w-1/3" />
            <Skeleton tone="base" className="h-3 w-2/3" />
            <Skeleton tone="base" className="h-2.5 w-1/2" />
          </div>
        </div>
      ))}
    </div>
  );
}

interface ResolutionCandidatesProps {
  artistId: number;
  enabled: boolean;
  saving: boolean;
  savingMbid: string | null;
  onSave: (mbid: string) => void;
}

export function ResolutionCandidates({ artistId, enabled, saving, savingMbid, onSave }: ResolutionCandidatesProps) {
  const query = useQuery({
    ...artistResolutionCandidatesQueryOptions(artistId),
    enabled,
  });

  const activeSavingMbid = saving ? savingMbid : null;

  if (query.isPending) return <CandidateSkeleton />;

  if (query.isError) {
    return (
      <Card className="flex flex-wrap items-center justify-between gap-3 p-3">
        <p role="alert" className="text-xs text-error sm:text-sm">
          Error: {query.error.message}
        </p>
        <button
          type="button"
          onClick={() => void query.refetch()}
          className="h-7 rounded-md border border-border px-2.5 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg"
        >
          Retry
        </button>
      </Card>
    );
  }

  const { candidates, fetched_at } = query.data;

  if (candidates.length === 0) {
    if (fetched_at === null) {
      return (
        <CandidatesMessage title="Candidates are still being collected">
          MusicBrainz candidates for this artist are being fetched in the background. Check back later.
        </CandidatesMessage>
      );
    }
    return (
      <CandidatesMessage title="No MusicBrainz candidates saved">
        The last snapshot did not contain any exact-name matches. Paste a MusicBrainz ID below if you know it.
      </CandidatesMessage>
    );
  }

  return (
    <ul className="flex flex-col gap-1.5">
      {candidates.map((candidate, index) => (
        <CandidateCard
          key={candidate.musicbrainz_id}
          candidate={candidate}
          index={index}
          saving={saving}
          isSaving={activeSavingMbid === candidate.musicbrainz_id}
          onUse={onSave}
        />
      ))}
    </ul>
  );
}
