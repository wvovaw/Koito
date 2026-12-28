import { Link } from "react-router";

import type { Artist, SimpleArtist } from "~/shared/api/client";

import { mediaPath } from "~/features/media";

import type { ConflictMergeDirection } from "../model/unresolved";

export interface ConflictInfo {
  existing: SimpleArtist;
  declined: boolean;
}

interface PromptProps {
  artist: Artist;
  conflict: ConflictInfo;
  merging: ConflictMergeDirection | null;
  mergeError: string | null;
  onConfirmMerge: (direction: ConflictMergeDirection) => void;
  onCancelConflict: () => void;
}

interface OptionProps {
  name: string;
  description: string;
  action: string;
  merging: boolean;
  disabled: boolean;
  onConfirm: () => void;
}

function DeclinedNotice({ existing }: { existing: SimpleArtist }) {
  return (
    <p role="alert" className="mb-3 rounded-md border border-error/40 bg-error/10 px-3 py-2 text-xs text-error">
      MusicBrainz ID was not saved. It already belongs to{" "}
      <Link to={mediaPath("Artist", existing.id)} className="underline hover:text-primary">
        {existing.name}
      </Link>
      .
    </p>
  );
}

function ConflictOption({ name, description, action, merging, disabled, onConfirm }: OptionProps) {
  let label = action;
  if (merging) {
    label = "Merging…";
  }
  return (
    <div className="flex flex-col gap-1.5 rounded-md border border-border bg-bg-secondary p-2.5">
      <p className="font-display text-sm font-semibold">{name}</p>
      <p className="text-[11px] leading-snug text-fg-secondary">{description}</p>
      <button
        type="button"
        disabled={disabled}
        onClick={onConfirm}
        className="mt-auto inline-flex min-h-7 items-center justify-center rounded-md bg-primary px-2.5 py-1 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:opacity-50"
      >
        {label}
      </button>
    </div>
  );
}

export function ArtistMbidConflictPrompt({
  artist,
  conflict,
  merging,
  mergeError,
  onConfirmMerge,
  onCancelConflict,
}: PromptProps) {
  if (conflict.declined) {
    return <DeclinedNotice existing={conflict.existing} />;
  }

  return (
    <div className="mb-3 flex flex-col gap-2.5 rounded-md border border-warning/50 bg-warning/10 px-3 py-2.5 text-xs">
      <p className="font-medium">
        This MusicBrainz ID already belongs to{" "}
        <Link to={mediaPath("Artist", conflict.existing.id)} className="underline hover:text-primary">
          {conflict.existing.name}
        </Link>
        .
      </p>
      <p className="text-fg-secondary">
        Choose which artist to keep. The other artist is merged into it and added as an alias; albums, tracks, plays,
        and credits are preserved.
      </p>
      <div className="grid gap-2 sm:grid-cols-2">
        <ConflictOption
          name={conflict.existing.name}
          description={`Existing artist. Keep it and merge ${artist.name} into it as an alias.`}
          action={`Keep ${conflict.existing.name} & merge ${artist.name}`}
          merging={merging === "current-into-existing"}
          disabled={merging !== null}
          onConfirm={() => onConfirmMerge("current-into-existing")}
        />
        <ConflictOption
          name={artist.name}
          description={`Current artist. Keep it, move the MusicBrainz ID and data from ${conflict.existing.name} into it, and add ${conflict.existing.name} as an alias.`}
          action={`Keep ${artist.name} & merge ${conflict.existing.name}`}
          merging={merging === "existing-into-current"}
          disabled={merging !== null}
          onConfirm={() => onConfirmMerge("existing-into-current")}
        />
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
  );
}
