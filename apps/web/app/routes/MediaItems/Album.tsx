import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router";

import LastPlayed from "~/components/LastPlayed";
import TopTracks from "~/components/TopTracks";
import { apiClient, unwrap } from "~/shared/api/client";
import { mergeAlbums } from "~/shared/api/operations";

import MediaLayout from "./MediaLayout";

export default function Album() {
  const id = Number(useParams().id);
  const {
    data: album,
    isPending,
    isError,
    error,
  } = useQuery({
    queryKey: ["album", id],
    enabled: Number.isFinite(id),
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/album/{id}", { params: { path: { id } } })),
  });
  const period = "all_time";

  if (isPending) return <p>Loading...</p>;
  if (isError) return <p className="error">Failed to load album: {error.message}</p>;

  return (
    <MediaLayout
      type="Album"
      title={album.title}
      img={album.image}
      id={album.id}
      rank={album.all_time_rank}
      musicbrainzId={album.musicbrainz_id}
      timeListened={album.time_listened}
      listenCount={album.listen_count}
      firstListen={album.first_listen}
      imgItemId={album.id}
      mergeFunc={mergeAlbums}
      mergeCleanerFunc={(r, removedId) => {
        r.artists = [];
        r.tracks = [];
        for (let i = 0; i < r.albums.length; i++) {
          if (r.albums[i].id === removedId) {
            r.albums.splice(i, 1);
          }
        }
        return r;
      }}
      subContent={
        <>
          {album.artists.length > 0 && !album.is_various_artists && (
            <p>
              By{" "}
              {
                <span key={album.artists[0].id}>
                  <Link className="hover:underline" to={`/artist/${album.artists[0].id}`}>
                    {album.artists[0].name}
                  </Link>
                </span>
              }
            </p>
          )}
          {album.is_various_artists && <p>By Various Artists</p>}
        </>
      }
    >
      <div className="flex flex-col gap-10 md:gap-12 mt-8">
        <div className="flex gap-10 md:gap-20 flex-wrap xl:flex-nowrap items-start">
          <TopTracks
            limit={8}
            period={period}
            albumId={album.id}
            showSeeMore
            className="max-w-[750px] lg:max-w-[450px]"
          />
          <div className="min-w-[350px] flex-1">
            <LastPlayed limit={11} albumId={album.id} showNowPlaying showSeeMore />
          </div>
        </div>
      </div>
    </MediaLayout>
  );
}
