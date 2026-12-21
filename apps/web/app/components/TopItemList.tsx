import { Link } from "react-router";

import type {
  Album,
  Artist,
  PaginatedAlbumsResponse,
  PaginatedArtistsResponse,
  PaginatedTracksResponse,
  Track,
} from "~/shared/api/client";

import { formatPlays } from "~/shared/lib/utils";
import MediaItem, { MediaItemSkeleton } from "~/shared/ui/MediaItem";

import ArtistLinks from "./ArtistLinks";

type Item = Album | Track | Artist;
type TopListData = PaginatedAlbumsResponse | PaginatedArtistsResponse | PaginatedTracksResponse;

interface Props {
  data: TopListData;
  slug: string;
  startIndex?: number;
  separators?: ConstrainBoolean;
  ranked?: boolean;
  type: "album" | "track" | "artist";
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
        const itemData: Item = item.item;
        return (
          <div key={`${type}-${itemData.id}`} style={{ fontSize: 12 }} className="mb-0.5">
            <ItemCard ranked={ranked} rank={item.rank} item={itemData} type={type} />
            {separators && index !== items.length - 1 && <div className="border-b border-(--color-bg-tertiary) mt-2" />}
          </div>
        );
      })}
      {showSeeMore && data.has_next_page && (
        <div className="flex items-center w-full mt-2">
          <Link
            to={slug}
            className="text-[13px] sm:text-[15px] inline-block w-fit mx-auto text-(--color-fg-secondary) hover:text-(--color-fg) hover:cursor-pointer"
          >
            SEE MORE →
          </Link>
        </div>
      )}
    </div>
  );
}

function ItemCard({
  item,
  type,
  rank,
  ranked,
}: {
  item: Item;
  type: "album" | "track" | "artist";
  rank: number;
  ranked?: boolean;
}) {
  const isAlbum = type === "album";
  const isArtist = type === "artist";
  const typedItem = item as Album & Track & Artist;

  const meta = isAlbum ? (
    typedItem.is_various_artists ? (
      "Various Artists"
    ) : (
      <ArtistLinks artists={[typedItem.artists[0]]} />
    )
  ) : !isArtist ? (
    <ArtistLinks artists={typedItem.artists} />
  ) : undefined;

  return (
    <table className="table-fixed w-full sm:text-[15px] text-[13px] border-collapse">
      <tbody>
        <tr>
          {ranked && (
            <td className="w-8 pr-3">
              <div className={`text-end ${rank === 1 ? "color-primary" : "color-fg-tertiary"}`}>
                {rank.toString().padStart(2, "0")}
              </div>
            </td>
          )}
          <td className="max-w-0 w-full pr-3 py-1">
            <MediaItem
              className="gap-2"
              image={typedItem.image}
              link={`/${type}/${typedItem.id}`}
              size="sm"
              title={isArtist ? typedItem.name : typedItem.title}
              alt={isArtist ? typedItem.name : typedItem.title}
              meta={meta}
              lazy
            />
          </td>
          <td className="w-[75px]">
            <div className="color-fg-secondary text-end">{formatPlays(typedItem.listen_count)}</div>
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
  type: "album" | "track" | "artist";
  className?: string;
}

export function TopItemListSkeleton({ count = 5, ranked, type, className }: SkeletonProps) {
  return (
    <div className={`flex flex-col gap-1 ${className} min-w-[350px]`}>
      {Array.from({ length: count }).map((_, i) => (
        <div key={i} style={{ fontSize: 12 }} className="mb-3">
          <table className="sm:text-[15px] text-[13px] border-collapse">
            <tbody>
              <tr>
                {ranked && (
                  <td className="pr-3">
                    <div className="w-5 h-3 bg-secondary animate-pulse rounded-(--border-radius)" />
                  </td>
                )}
                <td className="pr-3 py-1 w-full">
                  <MediaItemSkeleton size="sm" className="gap-2" subtitle={type === "track"} meta={type === "album"} />
                </td>
                <td className="min-w-[75px]">
                  <div className="flex justify-end">
                    <div className="w-14 h-3 bg-secondary animate-pulse rounded-(--border-radius)" />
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
