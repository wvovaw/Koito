import { ArrowUpRight } from "lucide-react";
import { Link } from "react-router";

import type { Artist } from "~/shared/api/client";

import MbzIcon from "~/components/icons/MbzIcon";
import { mediaPath } from "~/features/media";

import { reasonDetail } from "../model/unresolved";
import { MbidForm } from "./MbidForm";
import { MusicBrainzSearchLink } from "./MusicBrainzSearchLink";
import { ResolutionCandidates } from "./ResolutionCandidates";

interface Props {
  artist: Artist;
  saving: boolean;
  savingMbid: string | null;
  error: string | null;
  onSave: (mbid: string) => void;
}

interface MbidValueProps {
  mbid: string | null;
  withIcon?: boolean;
}

function MbidValue({ mbid, withIcon = false }: MbidValueProps) {
  if (!mbid) {
    return <span className="text-fg-tertiary">No MusicBrainz ID set</span>;
  }
  if (!withIcon) {
    return <code className="break-all font-mono text-[11px] text-fg-tertiary">{mbid}</code>;
  }
  return (
    <>
      <MbzIcon size={13} />
      <code className="break-all font-mono text-[11px] text-fg-secondary">{mbid}</code>
    </>
  );
}

function ReviewLinks({ artist }: { artist: Artist }) {
  const linkClass = "inline-flex items-center gap-1 text-fg-secondary hover:text-primary";
  return (
    <>
      <Link to={mediaPath("Artist", artist.id)} className={linkClass}>
        Open artist page
        <ArrowUpRight size={12} />
      </Link>
      <MusicBrainzSearchLink artistName={artist.name} className={linkClass}>
        Search on MusicBrainz
        <ArrowUpRight size={12} />
      </MusicBrainzSearchLink>
    </>
  );
}

function AmbiguousReview({ artist, saving, savingMbid, error, onSave }: Props) {
  return (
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
        <ReviewLinks artist={artist} />
        <MbidValue mbid={artist.musicbrainz_id} />
      </div>
    </div>
  );
}

function StandardReview({ artist, saving, error, onSave }: Props) {
  return (
    <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
      <div className="flex flex-col gap-2.5 text-xs">
        <div>
          <p className="font-medium text-fg-secondary">Why it needs review</p>
          <p className="mt-0.5 text-fg-secondary">{reasonDetail(artist)}</p>
        </div>
        <div>
          <p className="font-medium text-fg-secondary">MusicBrainz ID</p>
          <div className="mt-1 flex items-start gap-1.5">
            <MbidValue mbid={artist.musicbrainz_id} withIcon />
          </div>
        </div>
        <div className="flex flex-wrap gap-3 text-[11px] sm:text-xs">
          <ReviewLinks artist={artist} />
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
  );
}

export function UnresolvedArtistReview(props: Props) {
  if (props.artist.resolution_reason === "ambiguous") {
    return <AmbiguousReview {...props} />;
  }
  return <StandardReview {...props} />;
}
