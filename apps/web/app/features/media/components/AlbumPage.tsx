import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router";

import type { Album } from "~/shared/api/client";

import { TopTracks } from "~/features/charts";
import { LastPlayed } from "~/features/listens";
import { mergeAlbums } from "~/shared/api/operations";

import { albumQueryOptions } from "../api/queries";
import { mediaPath, parseMediaId } from "../model/query";
import { cleanAlbumMergeResults } from "../model/selectors";
import MediaLayout from "./MediaLayout";

export function AlbumPage({ initialAlbum }: { initialAlbum?: Album } = {}) {
  const id = parseMediaId(useParams().id);
  const { data: album, isPending, isError, error } = useQuery({ ...albumQueryOptions(id), initialData: initialAlbum });
  const period = "all_time";

  if (isPending) return <p>Loading...</p>;
  if (isError) return <p className="text-error">Failed to load album: {error.message}</p>;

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
      mergeCleanerFunc={cleanAlbumMergeResults}
      subContent={
        <>
          {album.artists.length > 0 && !album.is_various_artists && (
            <p>
              By{" "}
              {
                <span key={album.artists[0].id}>
                  <Link className="hover:underline" to={mediaPath("Artist", album.artists[0].id)}>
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
