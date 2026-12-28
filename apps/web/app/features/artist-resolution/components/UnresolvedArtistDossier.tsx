import { ArrowUpRight, ChevronDown, Save, Search } from "lucide-react";
import { useId, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "react-router";

import type { Artist, SimpleArtist } from "~/shared/api/client";

import MbzIcon from "~/components/icons/MbzIcon";
import { mediaPath } from "~/features/media";
import { countryName } from "~/shared/lib/countryName";

import {
  artistInitials,
  formatListenCount,
  isValidMbid,
  musicBrainzSearchUrl,
  reasonClass,
  reasonDetail,
  reasonLabel,
  type ConflictMergeDirection,
} from "../model/unresolved";
import { ResolutionCandidates } from "./ResolutionCandidates";

interface FormProps {
  artistName: string;
  initialValue: string;
  saving: boolean;
  serverError: string | null;
  onSave: (mbid: string) => void;
}

function MbidForm({ artistName, initialValue, saving, serverError, onSave }: FormProps) {
  const [value, setValue] = useState(initialValue);
  const [validationError, setValidationError] = useState("");
  const errorId = useId();
  const error = validationError || serverError;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = value.trim();
    if (!trimmed) {
      setValidationError("Enter a MusicBrainz ID");
      return;
    }
    if (!isValidMbid(trimmed)) {
      setValidationError("Enter a valid MusicBrainz ID (UUID)");
      return;
    }
    setValidationError("");
    onSave(trimmed);
  };

  return (
    <form onSubmit={handleSubmit} className="w-full">
      <div className="flex flex-col gap-2 sm:flex-row">
        <input
          type="text"
          value={value}
          onChange={(event) => {
            setValue(event.target.value);
            setValidationError("");
          }}
          aria-label={`MusicBrainz ID for ${artistName}`}
          aria-invalid={Boolean(error)}
          aria-describedby={error ? errorId : undefined}
          placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          spellCheck={false}
          disabled={saving}
          className="h-8 min-w-0 flex-1 rounded-md border border-border bg-bg px-2.5 font-mono text-xs text-fg placeholder:text-fg-tertiary disabled:opacity-60"
        />
        <button
          type="submit"
          disabled={saving}
          className="inline-flex h-8 shrink-0 items-center justify-center gap-1 rounded-md bg-primary px-2.5 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:opacity-50"
        >
          <Save size={13} />
          {saving ? "Saving…" : "Save MBID"}
        </button>
      </div>
      {error && (
        <p id={errorId} role="alert" className="mt-1 text-[11px] text-error">
          {error}
        </p>
      )}
    </form>
  );
}

interface MusicBrainzSearchLinkProps {
  artistName: string;
  className: string;
  title?: string;
  ariaLabel?: string;
  children: ReactNode;
}

function MusicBrainzSearchLink({ artistName, className, title, ariaLabel, children }: MusicBrainzSearchLinkProps) {
  return (
    <a
      href={musicBrainzSearchUrl(artistName)}
      target="_blank"
      rel="noreferrer"
      title={title}
      aria-label={ariaLabel}
      className={className}
    >
      {children}
    </a>
  );
}

interface ConflictInfo {
  existing: SimpleArtist;
  declined: boolean;
}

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
  const isAmbiguous = artist.resolution_reason === "ambiguous";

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
            {isOpen ? "Close" : "Review"}
            <ChevronDown size={13} className={`transition-transform ${isOpen ? "rotate-180" : ""}`} />
          </button>
        </div>
      </div>

      {isOpen && (
        <div id={panelId} className="border-t border-border bg-bg/40 px-3 py-3">
          {conflict &&
            (conflict.declined ? (
              <p
                role="alert"
                className="mb-3 rounded-md border border-error/40 bg-error/10 px-3 py-2 text-xs text-error"
              >
                MusicBrainz ID was not saved. It already belongs to{" "}
                <Link to={mediaPath("Artist", conflict.existing.id)} className="underline hover:text-primary">
                  {conflict.existing.name}
                </Link>
                .
              </p>
            ) : (
              <div className="mb-3 flex flex-col gap-2.5 rounded-md border border-warning/50 bg-warning/10 px-3 py-2.5 text-xs">
                <p className="font-medium">
                  This MusicBrainz ID already belongs to{" "}
                  <Link to={mediaPath("Artist", conflict.existing.id)} className="underline hover:text-primary">
                    {conflict.existing.name}
                  </Link>
                  .
                </p>
                <p className="text-fg-secondary">
                  Choose which artist to keep. The other artist is merged into it and added as an alias; albums, tracks,
                  plays, and credits are preserved.
                </p>
                <div className="grid gap-2 sm:grid-cols-2">
                  <div className="flex flex-col gap-1.5 rounded-md border border-border bg-bg-secondary p-2.5">
                    <p className="font-display text-sm font-semibold">{conflict.existing.name}</p>
                    <p className="text-[11px] leading-snug text-fg-secondary">
                      Existing artist. Keep it and merge {artist.name} into it as an alias.
                    </p>
                    <button
                      type="button"
                      disabled={merging !== null}
                      onClick={() => onConfirmMerge("current-into-existing")}
                      className="mt-auto inline-flex min-h-7 items-center justify-center rounded-md bg-primary px-2.5 py-1 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:opacity-50"
                    >
                      {merging === "current-into-existing"
                        ? "Merging…"
                        : `Keep ${conflict.existing.name} & merge ${artist.name}`}
                    </button>
                  </div>
                  <div className="flex flex-col gap-1.5 rounded-md border border-border bg-bg-secondary p-2.5">
                    <p className="font-display text-sm font-semibold">{artist.name}</p>
                    <p className="text-[11px] leading-snug text-fg-secondary">
                      Current artist. Keep it, move the MusicBrainz ID and data from {conflict.existing.name} into it,
                      and add {conflict.existing.name} as an alias.
                    </p>
                    <button
                      type="button"
                      disabled={merging !== null}
                      onClick={() => onConfirmMerge("existing-into-current")}
                      className="mt-auto inline-flex min-h-7 items-center justify-center rounded-md bg-primary px-2.5 py-1 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:opacity-50"
                    >
                      {merging === "existing-into-current"
                        ? "Merging…"
                        : `Keep ${artist.name} & merge ${conflict.existing.name}`}
                    </button>
                  </div>
                </div>
                <div>
                  <button
                    type="button"
                    disabled={merging !== null}
                    onClick={onCancelConflict}
                    className="inline-flex h-7 items-center justify-center rounded-md border border-border px-2.5 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg disabled:opacity-50"
                  >
                    No, keep separate
                  </button>
                </div>
                {mergeError && (
                  <p role="alert" className="text-[11px] text-error">
                    {mergeError}
                  </p>
                )}
              </div>
            ))}
          {isAmbiguous ? (
            <div className="flex flex-col gap-3">
              <div className="flex flex-col gap-0.5 text-xs">
                <p className="font-medium text-fg-secondary">Why it needs review</p>
                <p className="mt-0.5 text-fg-secondary">{reasonDetail(artist)}</p>
              </div>

              <div className="flex flex-col gap-1.5">
                <p className="font-display text-sm font-semibold">MusicBrainz candidates</p>
                <ResolutionCandidates artistId={artist.id} saving={saving} savingMbid={savingMbid} onSave={onSave} />
              </div>

              {error && (
                <p role="alert" className="text-[11px] text-error">
                  {error}
                </p>
              )}

              <details className="border-t border-border pt-2.5">
                <summary className="cursor-pointer text-[11px] font-medium text-fg-secondary">
                  Paste MusicBrainz ID manually
                </summary>
                <div className="mt-2 flex flex-col gap-1.5">
                  <p className="text-xs font-medium">Set MusicBrainz ID</p>
                  <MbidForm
                    key={`${artist.id}:${artist.musicbrainz_id ?? "none"}`}
                    artistName={artist.name}
                    initialValue={artist.musicbrainz_id ?? ""}
                    saving={saving}
                    serverError={null}
                    onSave={onSave}
                  />
                </div>
              </details>

              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-fg-secondary sm:text-xs">
                <Link to={mediaPath("Artist", artist.id)} className="inline-flex items-center gap-1 hover:text-primary">
                  Open artist page
                  <ArrowUpRight size={12} />
                </Link>
                <MusicBrainzSearchLink
                  artistName={artist.name}
                  className="inline-flex items-center gap-1 hover:text-primary"
                >
                  Search on MusicBrainz
                  <ArrowUpRight size={12} />
                </MusicBrainzSearchLink>
                {artist.musicbrainz_id ? (
                  <code className="break-all font-mono text-[11px] text-fg-tertiary">{artist.musicbrainz_id}</code>
                ) : (
                  <span className="text-fg-tertiary">No MusicBrainz ID set</span>
                )}
              </div>
            </div>
          ) : (
            <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
              <div className="flex flex-col gap-2.5 text-xs">
                <div>
                  <p className="font-medium text-fg-secondary">Why it needs review</p>
                  <p className="mt-0.5 text-fg-secondary">{reasonDetail(artist)}</p>
                </div>
                <div>
                  <p className="font-medium text-fg-secondary">MusicBrainz ID</p>
                  <div className="mt-1 flex items-start gap-1.5">
                    {artist.musicbrainz_id ? (
                      <>
                        <MbzIcon size={13} />
                        <code className="break-all font-mono text-[11px] text-fg-secondary">
                          {artist.musicbrainz_id}
                        </code>
                      </>
                    ) : (
                      <span className="text-fg-tertiary">No MusicBrainz ID set</span>
                    )}
                  </div>
                </div>
                <div className="flex flex-wrap gap-3 text-[11px] sm:text-xs">
                  <Link
                    to={mediaPath("Artist", artist.id)}
                    className="inline-flex items-center gap-1 text-fg-secondary hover:text-primary"
                  >
                    Open artist page
                    <ArrowUpRight size={12} />
                  </Link>
                  <MusicBrainzSearchLink
                    artistName={artist.name}
                    className="inline-flex items-center gap-1 text-fg-secondary hover:text-primary"
                  >
                    Search on MusicBrainz
                    <ArrowUpRight size={12} />
                  </MusicBrainzSearchLink>
                </div>
              </div>

              <div className="flex flex-col gap-1.5">
                <p className="text-xs font-medium">Set MusicBrainz ID</p>
                <MbidForm
                  key={`${artist.id}:${artist.musicbrainz_id ?? "none"}`}
                  artistName={artist.name}
                  initialValue={artist.musicbrainz_id ?? ""}
                  saving={saving}
                  serverError={error}
                  onSave={onSave}
                />
              </div>
            </div>
          )}
        </div>
      )}
    </article>
  );
}
