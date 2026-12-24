import { ArrowUpRight, Check, ChevronDown, ExternalLink, Save, Search } from "lucide-react";
import { useId, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "react-router";

import MbzIcon from "~/components/icons/MbzIcon";
import { mediaPath } from "~/features/media";
import { countryName } from "~/shared/lib/countryName";

import type { PrototypeArtist, PrototypeCandidate, PrototypeChoice, PrototypeVariant } from "./prototypeData";

import {
  artistInitials,
  formatListenCount,
  isValidMbid,
  musicBrainzSearchUrl,
  reasonClass,
  reasonLabel,
} from "../model/unresolved";

const AVATAR_TINTS = [
  "bg-primary/15 text-primary",
  "bg-info/15 text-info",
  "bg-warning/15 text-warning",
  "bg-success/15 text-success",
  "bg-accent/15 text-accent",
];

function countryFlag(code: string): string {
  return String.fromCodePoint(
    ...code
      .toUpperCase()
      .split("")
      .map((char) => 127397 + char.charCodeAt(0)),
  );
}

function candidateYears(candidate: PrototypeCandidate): string {
  if (!candidate.begin && !candidate.end) return candidate.ended ? "Ended" : "Years unknown";
  if (candidate.begin && candidate.end) return `${candidate.begin}–${candidate.end}`;
  if (candidate.begin) return `${candidate.begin}–`;
  return `–${candidate.end}`;
}

function candidateMeta(candidate: PrototypeCandidate, includeType = true): string {
  const parts: string[] = [];
  if (candidate.country) {
    const name = countryName(candidate.country);
    const flag = countryFlag(candidate.country);
    parts.push(`${flag} ${name}${candidate.area && candidate.area !== name ? ` · ${candidate.area}` : ""}`);
  } else {
    parts.push("No country on MusicBrainz");
  }
  if (includeType) {
    if (candidate.type) parts.push(candidate.type);
    if (candidate.gender) parts.push(candidate.gender);
  }
  parts.push(candidateYears(candidate));
  return parts.join(" · ");
}

function aliasText(candidate: PrototypeCandidate, limit = 2): string {
  if (candidate.aliases.length === 0) return "";
  const shown = candidate.aliases.slice(0, limit).join(", ");
  const extra = candidate.aliases.length - limit;
  return extra > 0 ? `${shown} +${extra} more` : shown;
}

interface AvatarProps {
  candidate: PrototypeCandidate;
  index: number;
  size: number;
  large?: boolean;
}

function CandidateAvatar({ candidate, index, size, large }: AvatarProps) {
  if (candidate.imageUrl) {
    return (
      <img
        src={candidate.imageUrl}
        alt=""
        loading="lazy"
        className="shrink-0 rounded-base border border-border object-cover"
        style={{ width: size, height: size }}
      />
    );
  }
  return (
    <div
      aria-hidden="true"
      className={`flex shrink-0 items-center justify-center rounded-base border border-border font-display font-semibold ${
        AVATAR_TINTS[index % AVATAR_TINTS.length]
      } ${large ? "text-base" : "text-[10px]"}`}
      style={{ width: size, height: size }}
    >
      {artistInitials(candidate.name)}
    </div>
  );
}

function CandidateTypeBadge({ candidate }: { candidate: PrototypeCandidate }) {
  if (!candidate.type && !candidate.gender) return null;
  return (
    <span className="inline-flex items-center rounded-full bg-bg-tertiary px-1.5 py-0.5 text-[10px] font-medium text-fg-secondary">
      {[candidate.type, candidate.gender].filter(Boolean).join(" · ")}
    </span>
  );
}

function CandidateLink({ candidate, compact = false }: { candidate: PrototypeCandidate; compact?: boolean }) {
  return (
    <a
      href={`https://musicbrainz.org/artist/${candidate.mbid}`}
      target="_blank"
      rel="noreferrer"
      className="inline-flex items-center gap-1 text-[11px] text-fg-secondary hover:text-primary"
    >
      <MbzIcon size={12} />
      {compact ? "MBZ" : "Open on MusicBrainz"}
      <ExternalLink size={11} />
    </a>
  );
}

interface ChooseProps {
  candidate: PrototypeCandidate;
  chosen: PrototypeChoice | null;
  onChoose: (candidate: PrototypeCandidate) => void;
  compact?: boolean;
}

function ChooseButton({ candidate, chosen, onChoose, compact }: ChooseProps) {
  const selected = chosen?.mbid === candidate.mbid;
  return (
    <button
      type="button"
      onClick={() => onChoose(candidate)}
      className={`inline-flex h-7 shrink-0 items-center justify-center gap-1 whitespace-nowrap rounded-md px-2 text-[11px] font-medium transition-colors ${
        selected ? "border border-success/60 bg-success/15 text-success" : "bg-primary text-bg hover:bg-primary-dim"
      }`}
    >
      {selected && <Check size={12} />}
      {selected ? "Selected" : compact ? "Use" : "Use this artist"}
    </button>
  );
}

function CandidateCards({
  candidates,
  chosen,
  onChoose,
}: {
  candidates: PrototypeCandidate[];
  chosen: PrototypeChoice | null;
  onChoose: (candidate: PrototypeCandidate) => void;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      {candidates.map((candidate, index) => {
        const selected = chosen?.mbid === candidate.mbid;
        return (
          <div
            key={candidate.mbid}
            className={`flex flex-wrap items-start gap-2.5 rounded-md border p-2.5 transition-colors sm:flex-nowrap ${
              selected ? "border-primary/60 bg-primary/5" : "border-border bg-bg-secondary"
            }`}
          >
            <CandidateAvatar candidate={candidate} index={index} size={44} />
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="font-display text-sm font-semibold">{candidate.name}</span>
                <CandidateTypeBadge candidate={candidate} />
              </div>
              <p className="text-xs font-medium text-fg">{candidate.disambiguation || "No disambiguation"}</p>
              <p className="text-[11px] leading-snug text-fg-tertiary">{candidateMeta(candidate)}</p>
              {candidate.aliases.length > 0 && (
                <p className="text-[11px] leading-snug text-fg-tertiary">Also known as: {aliasText(candidate)}</p>
              )}
              <p className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10px] text-fg-tertiary">
                <span>MBZ score {candidate.score}</span>
                <span className="font-mono">{candidate.mbid.slice(0, 8)}…</span>
              </p>
            </div>
            <div className="flex w-full flex-row items-center justify-between gap-2 pl-[54px] sm:w-auto sm:flex-col sm:items-stretch sm:pl-0">
              <ChooseButton candidate={candidate} chosen={chosen} onChoose={onChoose} />
              <CandidateLink candidate={candidate} compact />
            </div>
          </div>
        );
      })}
    </div>
  );
}

function CandidateMasterDetail({
  candidates,
  chosen,
  onChoose,
}: {
  candidates: PrototypeCandidate[];
  chosen: PrototypeChoice | null;
  onChoose: (candidate: PrototypeCandidate) => void;
}) {
  const [selectedMbid, setSelectedMbid] = useState(chosen?.candidate?.mbid ?? candidates[0]?.mbid ?? "");
  const selected = candidates.find((candidate) => candidate.mbid === selectedMbid) ?? candidates[0];
  const selectedIndex = candidates.findIndex((candidate) => candidate.mbid === selected.mbid);

  if (!selected) return null;

  return (
    <div className="grid gap-2 sm:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
      <div
        className="flex max-h-[320px] flex-col gap-1 overflow-auto pr-0.5"
        role="listbox"
        aria-label="MusicBrainz candidates"
      >
        {candidates.map((candidate, index) => {
          const isSelected = candidate.mbid === selected.mbid;
          const isChosen = chosen?.mbid === candidate.mbid;
          return (
            <button
              key={candidate.mbid}
              type="button"
              role="option"
              aria-selected={isSelected}
              onClick={() => setSelectedMbid(candidate.mbid)}
              className={`flex w-full items-center gap-2 rounded-md border p-2 text-left transition-colors ${
                isSelected ? "border-primary/50 bg-primary/10" : "border-transparent hover:bg-bg-tertiary/50"
              }`}
            >
              <CandidateAvatar candidate={candidate} index={index} size={32} />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="flex items-center gap-1.5 truncate font-display text-xs font-semibold">
                  {candidate.name}
                  {isChosen && (
                    <span className="inline-flex items-center gap-0.5 rounded-full bg-success/15 px-1.5 text-[9px] font-medium text-success">
                      <Check size={9} /> chosen
                    </span>
                  )}
                </span>
                <span className="truncate text-[10px] text-fg-secondary">
                  {candidate.disambiguation || "No disambiguation"}
                </span>
                <span className="truncate text-[10px] text-fg-tertiary">{candidateMeta(candidate, false)}</span>
              </span>
            </button>
          );
        })}
      </div>

      <div className="flex flex-col gap-2 rounded-md border border-border bg-bg-secondary p-3">
        <div className="flex items-start gap-3">
          <CandidateAvatar candidate={selected} index={selectedIndex} size={64} large />
          <div className="min-w-0">
            <div className="font-display text-base font-semibold">{selected.name}</div>
            <p className="text-xs font-medium text-fg">{selected.disambiguation || "No disambiguation"}</p>
            <p className="mt-1 text-[11px] text-fg-tertiary">{candidateMeta(selected, false)}</p>
          </div>
        </div>

        <dl className="grid grid-cols-2 gap-x-3 gap-y-1.5 text-[11px]">
          <div>
            <dt className="text-[10px] uppercase tracking-wide text-fg-tertiary">Type</dt>
            <dd>{[selected.type, selected.gender].filter(Boolean).join(" · ") || "—"}</dd>
          </div>
          <div>
            <dt className="text-[10px] uppercase tracking-wide text-fg-tertiary">Active</dt>
            <dd>{candidateYears(selected)}</dd>
          </div>
          <div>
            <dt className="text-[10px] uppercase tracking-wide text-fg-tertiary">Area</dt>
            <dd>{selected.area ?? "—"}</dd>
          </div>
          <div>
            <dt className="text-[10px] uppercase tracking-wide text-fg-tertiary">Search score</dt>
            <dd>{selected.score} / 100</dd>
          </div>
          <div className="col-span-2">
            <dt className="text-[10px] uppercase tracking-wide text-fg-tertiary">MusicBrainz ID</dt>
            <dd className="break-all font-mono text-[10px] text-fg-secondary">{selected.mbid}</dd>
          </div>
        </dl>

        {selected.aliases.length > 0 && (
          <div className="flex flex-col gap-1">
            <span className="text-[10px] uppercase tracking-wide text-fg-tertiary">Also known as</span>
            <div className="flex flex-wrap gap-1">
              {selected.aliases.map((alias) => (
                <span
                  key={alias}
                  className="rounded-full border border-border px-1.5 py-0.5 text-[10px] text-fg-secondary"
                >
                  {alias}
                </span>
              ))}
            </div>
          </div>
        )}

        <div className="mt-auto flex flex-wrap items-center gap-2 pt-1">
          <ChooseButton candidate={selected} chosen={chosen} onChoose={onChoose} />
          <CandidateLink candidate={selected} />
        </div>
      </div>
    </div>
  );
}

function CandidateTable({
  candidates,
  chosen,
  onChoose,
}: {
  candidates: PrototypeCandidate[];
  chosen: PrototypeChoice | null;
  onChoose: (candidate: PrototypeCandidate) => void;
}) {
  return (
    <div className="overflow-x-auto rounded-md border border-border">
      <table className="w-full min-w-[620px] border-collapse text-left text-xs">
        <thead className="bg-bg-tertiary/60 text-[10px] uppercase tracking-wide text-fg-tertiary">
          <tr>
            <th className="px-2.5 py-2 font-medium">Artist</th>
            <th className="px-2.5 py-2 font-medium">Country / area</th>
            <th className="px-2.5 py-2 font-medium">Type / years</th>
            <th className="px-2.5 py-2 font-medium">Match</th>
            <th className="px-2.5 py-2 font-medium" />
          </tr>
        </thead>
        <tbody>
          {candidates.map((candidate, index) => {
            const selected = chosen?.mbid === candidate.mbid;
            return (
              <tr key={candidate.mbid} className={`border-t border-border ${selected ? "bg-primary/5" : ""}`}>
                <td className="px-2.5 py-2 align-top">
                  <div className="flex items-start gap-2">
                    <CandidateAvatar candidate={candidate} index={index} size={32} />
                    <div className="min-w-0">
                      <div className="font-display text-xs font-semibold">{candidate.name}</div>
                      <div className="text-[11px] font-medium text-fg-secondary">
                        {candidate.disambiguation || "No disambiguation"}
                      </div>
                      {candidate.aliases.length > 0 && (
                        <div className="text-[10px] text-fg-tertiary">aka {aliasText(candidate, 1)}</div>
                      )}
                    </div>
                  </div>
                </td>
                <td className="px-2.5 py-2 align-top text-[11px] text-fg-secondary">
                  {candidate.country
                    ? `${countryFlag(candidate.country)} ${countryName(candidate.country)}${
                        candidate.area && candidate.area !== countryName(candidate.country)
                          ? ` · ${candidate.area}`
                          : ""
                      }`
                    : "No country"}
                </td>
                <td className="px-2.5 py-2 align-top text-[11px] text-fg-secondary">
                  <div>{[candidate.type, candidate.gender].filter(Boolean).join(" · ") || "—"}</div>
                  <div className="text-[10px] text-fg-tertiary">{candidateYears(candidate)}</div>
                </td>
                <td className="px-2.5 py-2 align-top">
                  <div className="text-[11px] tabular-nums text-fg-secondary">{candidate.score}</div>
                  <div className="mt-1 h-1 w-14 overflow-hidden rounded-full bg-bg-tertiary">
                    <div className="h-full rounded-full bg-primary" style={{ width: `${candidate.score}%` }} />
                  </div>
                </td>
                <td className="px-2.5 py-2 align-top">
                  <div className="flex flex-col items-start gap-1.5">
                    <ChooseButton candidate={candidate} chosen={chosen} onChoose={onChoose} compact />
                    <CandidateLink candidate={candidate} compact />
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function PrototypeState({ artist, chosen }: { artist: PrototypeArtist; chosen: PrototypeChoice | null }) {
  return (
    <div
      className={`flex items-start gap-2 rounded-md border px-2.5 py-2 text-[11px] ${
        chosen ? "border-success/50 bg-success/10" : "border-border bg-bg-secondary/50"
      }`}
    >
      <span className={`mt-1 h-1.5 w-1.5 shrink-0 rounded-full ${chosen ? "bg-success" : "bg-fg-tertiary"}`} />
      <div className="min-w-0">
        {chosen ? (
          <>
            <span className="font-medium">Prototype mock PATCH:</span>{" "}
            <code className="break-all font-mono text-[10px] text-fg-secondary">
              /apis/web/v1/artist/{artist.id} {'{"mbid":"'}
              {chosen.mbid}
              {'"}'}
            </code>
            <span className="text-fg-tertiary">
              {" "}
              → {chosen.country ? `resolved · ${countryName(chosen.country)}` : "lookup country from MusicBrainz"}
            </span>
          </>
        ) : (
          <>
            <span className="font-medium">No candidate selected.</span>{" "}
            <span className="text-fg-tertiary">
              Choosing an artist would send the existing artist MBID PATCH and refresh the list.
            </span>
          </>
        )}
      </div>
    </div>
  );
}

interface ManualFormProps {
  artistName: string;
  initialValue: string;
  onSave: (mbid: string) => void;
}

function ManualMbidForm({ artistName, initialValue, onSave }: ManualFormProps) {
  const [value, setValue] = useState(initialValue);
  const [validationError, setValidationError] = useState("");
  const errorId = useId();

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
          aria-label={`Manual MusicBrainz ID for ${artistName}`}
          aria-invalid={Boolean(validationError)}
          aria-describedby={validationError ? errorId : undefined}
          placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          spellCheck={false}
          className="h-8 min-w-0 flex-1 rounded-md border border-border bg-bg px-2.5 font-mono text-xs text-fg placeholder:text-fg-tertiary"
        />
        <button
          type="submit"
          className="inline-flex h-8 shrink-0 items-center justify-center gap-1 rounded-md bg-primary px-2.5 text-xs font-medium text-bg transition-colors hover:bg-primary-dim"
        >
          <Save size={13} />
          Save MBID
        </button>
      </div>
      {validationError && (
        <p id={errorId} role="alert" className="mt-1 text-[11px] text-error">
          {validationError}
        </p>
      )}
    </form>
  );
}

function SearchLink({ artistName, children }: { artistName: string; children: ReactNode }) {
  return (
    <a href={musicBrainzSearchUrl(artistName)} target="_blank" rel="noreferrer" className="contents">
      {children}
    </a>
  );
}

interface Props {
  artist: PrototypeArtist;
  isOpen: boolean;
  variant: PrototypeVariant;
  chosen: PrototypeChoice | null;
  onToggle: () => void;
  onChoose: (candidate: PrototypeCandidate) => void;
  onChooseManual: (mbid: string) => void;
}

export function PrototypeCandidateDossier({
  artist,
  isOpen,
  variant,
  chosen,
  onToggle,
  onChoose,
  onChooseManual,
}: Props) {
  const panelId = `prototype-artist-dossier-${artist.id}`;
  const hasMeta = Boolean(artist.country || artist.musicbrainz_id);
  const candidates = artist.candidates ?? [];
  const total = artist.totalCandidateCount ?? candidates.length;
  const candidateCountLabel =
    total > candidates.length
      ? `Showing top ${candidates.length} of ${total} exact-name matches`
      : `${candidates.length} exact-name ${candidates.length === 1 ? "match" : "matches"}`;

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
          <SearchLink artistName={artist.name}>
            <span
              title="Search on MusicBrainz"
              aria-label={`Search ${artist.name} on MusicBrainz`}
              className="inline-flex h-7 w-7 items-center justify-center rounded-md border border-border text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg"
            >
              <Search size={13} />
            </span>
          </SearchLink>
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
        <div id={panelId} className="flex flex-col gap-3 border-t border-border bg-bg/40 px-3 py-3">
          <div className="flex flex-col gap-0.5 text-xs">
            <p className="font-medium text-fg-secondary">Why it needs review</p>
            <p className="mt-0.5 text-fg-secondary">
              Multiple MusicBrainz artists have this exact name. Pick the right one below — or paste a MusicBrainz ID
              manually.
            </p>
          </div>

          <div className="flex items-baseline justify-between gap-2">
            <p className="font-display text-sm font-semibold">MusicBrainz candidates</p>
            <span className="text-[11px] text-fg-tertiary">{candidateCountLabel}</span>
          </div>

          {variant === "A" && <CandidateCards candidates={candidates} chosen={chosen} onChoose={onChoose} />}
          {variant === "B" && <CandidateMasterDetail candidates={candidates} chosen={chosen} onChoose={onChoose} />}
          {variant === "C" && <CandidateTable candidates={candidates} chosen={chosen} onChoose={onChoose} />}

          <PrototypeState artist={artist} chosen={chosen} />

          <details className="border-t border-border pt-2.5">
            <summary className="cursor-pointer text-[11px] font-medium text-fg-secondary">
              Paste MusicBrainz ID manually
            </summary>
            <div className="mt-2">
              <ManualMbidForm
                key={`${artist.id}:${artist.musicbrainz_id ?? "none"}`}
                artistName={artist.name}
                initialValue={artist.musicbrainz_id ?? ""}
                onSave={onChooseManual}
              />
            </div>
          </details>

          <div className="flex flex-wrap gap-3 text-[11px] sm:text-xs">
            <Link
              to={mediaPath("Artist", artist.id)}
              className="inline-flex items-center gap-1 text-fg-secondary hover:text-primary"
            >
              Open artist page
              <ArrowUpRight size={12} />
            </Link>
            <SearchLink artistName={artist.name}>
              <span className="inline-flex items-center gap-1 text-fg-secondary hover:text-primary">
                Search on MusicBrainz
                <ArrowUpRight size={12} />
              </span>
            </SearchLink>
          </div>
        </div>
      )}
    </article>
  );
}
