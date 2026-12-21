import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router";

import LastPlayed from "~/components/LastPlayed";
import { apiClient, unwrap } from "~/shared/api/client";
import { mergeTracks } from "~/shared/api/operations";

import MediaLayout from "./MediaLayout";

export default function Track() {
  const id = Number(useParams().id);
  const trackQuery = useQuery({
    queryKey: ["track", id],
    enabled: Number.isFinite(id),
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/track/{id}", { params: { path: { id } } })),
  });
  const track = trackQuery.data;
  const albumId = track?.album_id;
  const albumQuery = useQuery({
    queryKey: ["album", albumId],
    enabled: albumId !== undefined,
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/album/{id}", { params: { path: { id: albumId! } } })),
  });

  if (trackQuery.isPending) return <p>Loading...</p>;
  if (trackQuery.isError) return <p className="error">Failed to load track: {trackQuery.error.message}</p>;
  if (albumQuery.isPending) return <p>Loading...</p>;
  if (albumQuery.isError) {
    return <p className="error">Failed to load album for track: {albumQuery.error.message}</p>;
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
      mergeCleanerFunc={(r, removedId) => {
        r.albums = [];
        r.artists = [];
        for (let i = 0; i < r.tracks.length; i++) {
          if (r.tracks[i].id === removedId) {
            r.tracks.splice(i, 1);
          }
        }
        return r;
      }}
      subContent={
        <>
          {track.artists.length > 0 && (
            <p>
              By{" "}
              {track.artists.map((artist, i: number) => (
                <span key={artist.id}>
                  {i > 0 && i !== track.artists.length - 1 && ", "}
                  {i === track.artists.length - 1 && track.artists.length > 1 ? " and " : ""}
                  <Link className="hover:underline" to={`/artist/${artist.id}`}>
                    {artist.name}
                  </Link>
                </span>
              ))}
            </p>
          )}
          <p>
            Appears on{" "}
            <Link className="hover:underline" to={`/album/${track.album_id}`}>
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
