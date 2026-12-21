import type { ReactNode } from "react";

import { Link } from "react-router";

import type { Album, Artist, RankedAlbum, RankedArtist, RankedTrack, Track } from "~/shared/api/client";

import { formatPlays } from "~/shared/lib/utils";
import ArtistLinks from "~/shared/ui/ArtistLinks";
import MediaItem, { MediaItemSkeleton } from "~/shared/ui/MediaItem";
import { Skeleton } from "~/shared/ui/Skeleton";

import type { PaginatedData } from "../model/selectors";
import type { TopKind } from "../model/top";

type Item = Album | Track | Artist;
type RankedItem = RankedAlbum | RankedArtist | RankedTrack;

interface Props {
  data: PaginatedData<RankedItem>;
  slug: string;
  startIndex?: number;
  separators?: ConstrainBoolean;
  ranked?: boolean;
  type: TopKind;
  className?: string;
  showSeeMore?: boolean;
}
export default function TopItemList({
  data,
  slug,
  separators,
  startIndex,
  type,
  className,
  ranked,
  showSeeMore,
}: Props) {
  const items = startIndex ? data.items.slice(startIndex - 1) : data.items;
  return (
    <div className={`flex flex-col gap-1 ${className} min-w-[200px]`}>
      {items.map((item, index) => {
        const itemData = item.item;
        return (
          <div key={`${type}-${itemData.id}`} style={{ fontSize: 12 }} className="mb-0.5">
            <ItemCard ranked={ranked} rank={item.rank} item={itemData} type={type} />
            {separators && index !== items.length - 1 && <div className="border-b border-border mt-2" />}
          </div>
        );
      })}
      {showSeeMore && data.has_next_page && (
        <div className="flex items-center w-full mt-2">
          <Link
            to={slug}
            className="text-[13px] sm:text-[15px] inline-block w-fit mx-auto text-fg-secondary hover:text-fg hover:cursor-pointer"
          >
            SEE MORE →
          </Link>
        </div>
      )}
    </div>
  );
}

function isArtist(item: Item): item is Artist {
  return "name" in item;
}

function isAlbum(item: Item): item is Album {
  return "is_various_artists" in item;
}

function ItemCard({ item, type, rank, ranked }: { item: Item; type: TopKind; rank: number; ranked?: boolean }) {
  let title: string;
  let meta: ReactNode;
  if (isArtist(item)) {
    title = item.name;
    meta = undefined;
  } else if (isAlbum(item)) {
    title = item.title;
    meta = item.is_various_artists ? (
      "Various Artists"
    ) : (
      <ArtistLinks artists={item.artists?.length ? [item.artists[0]] : []} />
    );
  } else {
    title = item.title;
    meta = <ArtistLinks artists={item.artists} />;
  }

  return (
    <table className="table-fixed w-full sm:text-[15px] text-[13px] border-collapse">
      <tbody>
        <tr>
          {ranked && (
            <td className="w-8 pr-3">
              <div className={`text-end ${rank === 1 ? "text-primary" : "text-fg-tertiary"}`}>
                {rank.toString().padStart(2, "0")}
              </div>
            </td>
          )}
          <td className="max-w-0 w-full pr-3 py-1">
            <MediaItem
              className="gap-2"
              image={item.image}
              link={`/${type}/${item.id}`}
              size="sm"
              title={title}
              alt={title}
              meta={meta}
              lazy
            />
          </td>
          <td className="w-[75px]">
            <div className="text-fg-secondary text-end">{formatPlays(item.listen_count)}</div>
          </td>
        </tr>
      </tbody>
    </table>
  );
}

interface SkeletonProps {
  count?: number;
  ranked?: boolean;
  separators?: boolean;
  type: TopKind;
  className?: string;
}

export function TopItemListSkeleton({ count = 5, ranked, type, className }: SkeletonProps) {
  const rows = Array.from({ length: count }, (_, index) => `top-item-list-skeleton-${type}-${index + 1}`);
  return (
    <div className={`flex flex-col gap-1 ${className} min-w-[350px]`}>
      {rows.map((rowKey) => (
        <div key={rowKey} style={{ fontSize: 12 }} className="mb-3">
          <table className="sm:text-[15px] text-[13px] border-collapse">
            <tbody>
              <tr>
                {ranked && (
                  <td className="pr-3">
                    <Skeleton className="w-5 h-3" />
                  </td>
                )}
                <td className="pr-3 py-1 w-full">
                  <MediaItemSkeleton size="sm" className="gap-2" subtitle={type === "track"} meta={type === "album"} />
                </td>
                <td className="min-w-[75px]">
                  <div className="flex justify-end">
                    <Skeleton className="w-14 h-3" />
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      ))}
    </div>
  );
}
