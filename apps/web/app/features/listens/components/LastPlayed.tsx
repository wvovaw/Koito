import { useQuery } from "@tanstack/react-query";
import { lazy, useState } from "react";
import { Link } from "react-router";

import type { Listen } from "~/shared/api/client";

import CardHeader from "~/shared/ui/CardHeader";
import { LazyBoundary } from "~/shared/ui/LazyBoundary";
import { Skeleton } from "~/shared/ui/Skeleton";

import { useDeleteListen } from "../api/mutations";
import { lastListensQueryOptions, nowPlayingQueryOptions } from "../api/queries";
import ListensTable from "./ListensTable";
const TrackMergeModal = lazy(() => import("./TrackMergeModal"));

interface Props {
  limit: number;
  artistId?: number;
  albumId?: number;
  trackId?: number;
  hideArtists?: boolean;
  showNowPlaying?: boolean;
  showSeeMore?: boolean;
}

const sizeClasses = "w-full";

const columnsClasses = "grid grid-cols-1 @min-[1000px]:grid-cols-2 @min-[1000px]:gap-x-10";

export default function LastPlays(props: Props) {
  const args = {
    limit: props.limit,
    period: "all_time" as const,
    artist_id: props.artistId,
    album_id: props.albumId,
    track_id: props.trackId,
    page: 0,
  };
  const { isPending, isError, data, error } = useQuery(lastListensQueryOptions(args));
  const { data: npData } = useQuery(nowPlayingQueryOptions());

  const header = "Last played";

  const { deletedIds, deleteListen } = useDeleteListen();
  const [mergeTrack, setMergeTrack] = useState<Listen["track"] | null>(null);

  const playing = npData?.currently_playing ? npData : undefined;

  const showNP = (): boolean => {
    if (!props.showNowPlaying || !playing) return false;

    const { albumId, artistId, trackId } = props;
    const track = playing.track;

    if (!albumId && !artistId && !trackId) return true;

    if (albumId) return track.album_id === albumId;
    if (artistId) return track.artists.some((a) => a.id === artistId);
    if (trackId) return track.id === trackId;

    return false;
  };

  let params = "";
  params += props.artistId ? `&artist_id=${props.artistId}` : "";
  params += props.albumId ? `&album_id=${props.albumId}` : "";
  params += props.trackId ? `&track_id=${props.trackId}` : "";

  if (isPending) {
    return <LastPlaysSkeleton limit={props.limit} />;
  } else if (isError) {
    return (
      <div className={`${sizeClasses}`}>
        <h3>{header}</h3>
        <p className="text-error">Error: {error.message}</p>
      </div>
    );
  }

  const listens = data.items.filter((item) => !deletedIds.has(item.id));
  const isNowPlaying = showNP();
  const splitIndex = Math.min(
    listens.length,
    Math.max(0, Math.ceil((listens.length + (isNowPlaying ? 1 : 0)) / 2) - (isNowPlaying ? 1 : 0)),
  );
  const firstColumn = listens.slice(0, splitIndex);
  const secondColumn = listens.slice(splitIndex);

  return (
    <>
      <div className={`@container text-[13px] sm:text-[15px] ${sizeClasses}`}>
        <CardHeader to={`/listens?period=all_time${params}`}>{header}</CardHeader>
        {listens.length < 1 && !isNowPlaying ? (
          "Nothing to show"
        ) : (
          <div className={columnsClasses}>
            <div className="mt-6">
              <ListensTable
                listens={firstColumn}
                npData={playing}
                showNP={isNowPlaying}
                hideArtists={props.hideArtists}
                onDelete={deleteListen}
                onMerge={setMergeTrack}
                className=""
              />
            </div>
            {secondColumn.length > 0 && (
              <div className="border-t border-border @min-[1000px]:mt-6 @min-[1000px]:border-t-0">
                <ListensTable
                  listens={secondColumn}
                  npData={playing}
                  showNP={false}
                  hideArtists={props.hideArtists}
                  onDelete={deleteListen}
                  onMerge={setMergeTrack}
                  className=""
                />
              </div>
            )}
          </div>
        )}
        {props.showSeeMore && data.has_next_page && (
          <div className="flex items-center w-full mt-2">
            <Link
              to={`/listens?period=all_time${params}`}
              className="inline-block w-fit mx-auto text-fg-secondary hover:text-fg hover:cursor-pointer"
            >
              SEE MORE →
            </Link>
          </div>
        )}
      </div>
      {mergeTrack && (
        <LazyBoundary fallback={null}>
          <TrackMergeModal track={mergeTrack} onClose={() => setMergeTrack(null)} />
        </LazyBoundary>
      )}
    </>
  );
}

interface LastPlaysSkeleton {
  limit: number;
}

export function LastPlaysSkeleton({ limit }: LastPlaysSkeleton) {
  const firstCount = Math.ceil(limit / 2);
  const columns = [
    { key: "first", count: firstCount },
    { key: "second", count: limit - firstCount },
  ];

  return (
    <div className={`@container text-[13px] sm:text-[15px] ${sizeClasses}`}>
      <CardHeader>Last played</CardHeader>
      <div className={columnsClasses}>
        {columns.map((column) => {
          const rowKeys = Array.from(
            { length: column.count },
            (_, index) => `last-played-skeleton-${column.key}-row-${index + 1}`,
          );
          return (
            <div key={column.key} className={`flex flex-col ${column.key === "first" ? "mt-6" : "@min-[1000px]:mt-6"}`}>
              {rowKeys.map((rowKey) => (
                <div key={rowKey} className="flex items-center gap-3.5 py-3 last:border-none">
                  {/* Thumbnail */}
                  <Skeleton className="w-10 h-10 shrink-0" />
                  {/* Track + artist */}
                  <div className="flex flex-col gap-1.5 flex-1 min-w-0">
                    <Skeleton className="h-3.5 w-40" />
                  </div>
                  {/* Timestamp */}
                  <Skeleton className="h-3 w-16 shrink-0" />
                </div>
              ))}
            </div>
          );
        })}
      </div>
    </div>
  );
}
