import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router";

import type { Artist } from "~/shared/api/client";

import { TopTracks } from "~/features/charts";
import { LastPlayed } from "~/features/listens";
import { mergeArtists } from "~/shared/api/operations";

import { artistQueryOptions } from "../api/queries";
import { parseMediaId } from "../model/query";
import { cleanArtistMergeResults } from "../model/selectors";
import ArtistAlbums from "./ArtistAlbums";
import MediaLayout from "./MediaLayout";

export function ArtistPage({ initialArtist }: { initialArtist?: Artist } = {}) {
  const id = parseMediaId(useParams().id);
  const {
    data: artist,
    isPending,
    isError,
    error,
  } = useQuery({ ...artistQueryOptions(id), initialData: initialArtist });
  const period = "all_time";

  if (isPending) return <p>Loading...</p>;
  if (isError) return <p className="text-error">Failed to load artist: {error.message}</p>;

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
      mergeCleanerFunc={cleanArtistMergeResults}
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
        <ArtistAlbums artistId={artist.id} name={artist.name} />
      </div>
    </MediaLayout>
  );
}
