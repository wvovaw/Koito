import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router";

import type { Track } from "~/shared/api/client";

import { LastPlayed } from "~/features/listens";
import { mergeTracks } from "~/shared/api/operations";

import { albumQueryOptions, trackQueryOptions } from "../api/queries";
import { mediaPath, parseMediaId } from "../model/query";
import { cleanTrackMergeResults } from "../model/selectors";
import MediaLayout from "./MediaLayout";

export function TrackPage({ initialTrack }: { initialTrack?: Track } = {}) {
  const id = parseMediaId(useParams().id);
  const trackQuery = useQuery({ ...trackQueryOptions(id), initialData: initialTrack });
  const track = trackQuery.data;
  const albumId = track?.album_id;
  const albumQuery = useQuery(albumQueryOptions(albumId));

  if (trackQuery.isPending) return <p>Loading...</p>;
  if (trackQuery.isError) return <p className="text-error">Failed to load track: {trackQuery.error.message}</p>;
  if (albumQuery.isPending) return <p>Loading...</p>;
  if (albumQuery.isError) {
    return <p className="text-error">Failed to load album for track: {albumQuery.error.message}</p>;
  }
  if (!track) return <p>Loading...</p>;
  const album = albumQuery.data;
  if (!album) return <p>Loading...</p>;

  return (
    <MediaLayout
      type="Track"
      title={track.title}
      img={track.image}
      id={track.id}
      rank={track.all_time_rank}
      musicbrainzId={track.musicbrainz_id}
      timeListened={track.time_listened}
      listenCount={track.listen_count}
      firstListen={track.first_listen}
      imgItemId={track.album_id}
      mergeFunc={mergeTracks}
      mergeCleanerFunc={cleanTrackMergeResults}
      subContent={
        <>
          {track.artists.length > 0 && (
            <p>
              By{" "}
              {track.artists.map((artist, i: number) => (
                <span key={artist.id}>
                  {i > 0 && i !== track.artists.length - 1 && ", "}
                  {i === track.artists.length - 1 && track.artists.length > 1 ? " and " : ""}
                  <Link className="hover:underline" to={mediaPath("Artist", artist.id)}>
                    {artist.name}
                  </Link>
                </span>
              ))}
            </p>
          )}
          <p>
            Appears on{" "}
            <Link className="hover:underline" to={mediaPath("Album", track.album_id)}>
              {album.title}
            </Link>
          </p>
        </>
      }
    >
      <div className="flex flex-col gap-10 md:gap-20 mt-8">
        <div className="min-w-[350px] flex-1">
          <LastPlayed limit={11} trackId={track.id} showNowPlaying />
        </div>
      </div>
    </MediaLayout>
  );
}
