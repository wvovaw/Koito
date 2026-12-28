import { ChevronDown, Search } from "lucide-react";
import { Link } from "react-router";

import type { Artist } from "~/shared/api/client";

import MbzIcon from "~/components/icons/MbzIcon";
import { mediaPath } from "~/features/media";
import { countryName } from "~/shared/lib/countryName";

import {
  artistInitials,
  formatListenCount,
  reasonClass,
  reasonLabel,
  type ConflictMergeDirection,
} from "../model/unresolved";
import { ArtistMbidConflictPrompt, type ConflictInfo } from "./ArtistMbidConflictPrompt";
import { MusicBrainzSearchLink } from "./MusicBrainzSearchLink";
import { UnresolvedArtistReview } from "./UnresolvedArtistReview";

interface Props {
  artist: Artist;
  isOpen: boolean;
  saving: boolean;
  savingMbid: string | null;
  error: string | null;
  conflict: ConflictInfo | null;
  merging: ConflictMergeDirection | null;
  mergeError: string | null;
  onConfirmMerge: (direction: ConflictMergeDirection) => void;
  onCancelConflict: () => void;
  onToggle: () => void;
  onSave: (mbid: string) => void;
}

export function UnresolvedArtistDossier({
  artist,
  isOpen,
  saving,
  savingMbid,
  error,
  conflict,
  merging,
  mergeError,
  onConfirmMerge,
  onCancelConflict,
  onToggle,
  onSave,
}: Props) {
  const panelId = `artist-dossier-${artist.id}`;
  const hasMeta = Boolean(artist.country || artist.musicbrainz_id);
  const toggleLabel = isOpen ? "Close" : "Review";

  return (
    <article
      className={`overflow-hidden rounded-base border bg-bg-secondary transition-colors ${
        isOpen ? "border-primary/60" : "border-border hover:border-fg-tertiary/60"
      }`}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2.5 sm:flex-nowrap">
        <div className="flex w-16 shrink-0 flex-col items-start">
          <span className="font-display text-base font-semibold tabular-nums sm:text-lg">
            {formatListenCount(artist.listen_count)}
          </span>
          <span className="text-[11px] leading-tight text-fg-tertiary">plays</span>
        </div>

        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <div
            aria-hidden="true"
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-border bg-bg-tertiary font-display text-[10px] font-semibold text-fg-secondary"
          >
            {artistInitials(artist.name)}
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <Link
                to={mediaPath("Artist", artist.id)}
                className="truncate font-display text-sm font-semibold hover:text-primary sm:text-base"
              >
                {artist.name}
              </Link>
              <span
                className={`inline-flex items-center gap-1 whitespace-nowrap rounded-full px-1.5 py-0.5 text-[11px] font-medium ${reasonClass(artist)}`}
              >
                <span className="h-1 w-1 rounded-full bg-current" />
                {reasonLabel(artist)}
              </span>
            </div>
            {hasMeta && (
              <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] leading-tight text-fg-tertiary sm:text-xs">
                {artist.country && <span>{countryName(artist.country)}</span>}
                {artist.musicbrainz_id && (
                  <span className="inline-flex items-center gap-1" title={`MusicBrainz ID: ${artist.musicbrainz_id}`}>
                    <MbzIcon size={11} />
                    <span className="font-mono">{artist.musicbrainz_id.slice(0, 8)}…</span>
                  </span>
                )}
              </p>
            )}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <MusicBrainzSearchLink
            artistName={artist.name}
            title="Search on MusicBrainz"
            ariaLabel={`Search ${artist.name} on MusicBrainz`}
            className="inline-flex h-7 w-7 items-center justify-center rounded-md border border-border text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg"
          >
            <Search size={13} />
          </MusicBrainzSearchLink>
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={isOpen}
            aria-controls={panelId}
            className="inline-flex h-7 items-center gap-1 rounded-md border border-border px-2 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg"
          >
            {toggleLabel}
            <ChevronDown size={13} className={`transition-transform ${isOpen ? "rotate-180" : ""}`} />
          </button>
        </div>
      </div>

      {isOpen && (
        <div id={panelId} className="border-t border-border bg-bg/40 px-3 py-3">
          {conflict && (
            <ArtistMbidConflictPrompt
              artist={artist}
              conflict={conflict}
              merging={merging}
              mergeError={mergeError}
              onConfirmMerge={onConfirmMerge}
              onCancelConflict={onCancelConflict}
            />
          )}
          <UnresolvedArtistReview
            artist={artist}
            saving={saving}
            savingMbid={savingMbid}
            error={error}
            onSave={onSave}
          />
        </div>
      )}
    </article>
  );
}
