import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router";

import ArtistAlbums from "~/components/ArtistAlbums";
import LastPlayed from "~/components/LastPlayed";
import TopTracks from "~/components/TopTracks";
import { apiClient, unwrap } from "~/shared/api/client";
import { mergeArtists } from "~/shared/api/operations";

import MediaLayout from "./MediaLayout";

export default function Artist() {
  const id = Number(useParams().id);
  const {
    data: artist,
    isPending,
    isError,
    error,
  } = useQuery({
    queryKey: ["artist", id],
    enabled: Number.isFinite(id),
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/artist/{id}", { params: { path: { id } } })),
  });
  const period = "all_time";

  if (isPending) return <p>Loading...</p>;
  if (isError) return <p className="error">Failed to load artist: {error.message}</p>;

  return (
    <MediaLayout
      type="Artist"
      title={artist.name}
      img={artist.image}
      id={artist.id}
      rank={artist.all_time_rank}
      musicbrainzId={artist.musicbrainz_id}
      timeListened={artist.time_listened}
      listenCount={artist.listen_count}
      firstListen={artist.first_listen}
      imgItemId={artist.id}
      mergeFunc={mergeArtists}
      mergeCleanerFunc={(r, removedId) => {
        r.albums = [];
        r.tracks = [];
        for (let i = 0; i < r.artists.length; i++) {
          if (r.artists[i].id === removedId) {
            r.artists.splice(i, 1);
          }
        }
        return r;
      }}
      subContent={<></>}
    >
      <div className="flex flex-col gap-14">
        <div className="flex flex-col gap-10 md:gap-12 mt-8">
          <div className="flex gap-10 md:gap-20 flex-wrap xl:flex-nowrap items-start">
            <TopTracks
              limit={8}
              period={period}
              artistId={artist.id}
              showSeeMore
              className="max-w-[750px] lg:max-w-[450px]"
            />
            <div className="min-w-[350px] flex-1">
              <LastPlayed limit={11} artistId={artist.id} showNowPlaying showSeeMore />
            </div>
          </div>
        </div>
        <ArtistAlbums artistId={artist.id} name={artist.name} period="all_time" />
      </div>
    </MediaLayout>
  );
}
