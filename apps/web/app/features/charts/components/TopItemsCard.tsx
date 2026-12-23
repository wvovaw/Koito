import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";

import { isPeriod, type Album, type Artist, type Period } from "~/shared/api/client";
import { easedFadeGradient } from "~/shared/lib/color";
import { formatPlays } from "~/shared/lib/utils";
import ArtistLinks from "~/shared/ui/ArtistLinks";
import { Card } from "~/shared/ui/Card";
import { hasImage, ImagePlaceholder } from "~/shared/ui/Image";
import MediaItem from "~/shared/ui/MediaItem";

import { topCardQueryOptions } from "../api/queries";
import { topConfig, type TopCardKind } from "../model/top";
import { TopCardSkeleton } from "./TopCardSkeleton";
import { TopHeader, topPeriodPicker } from "./TopHeader";

interface Props {
  period: string;
  onPeriodChange?: (period: Period) => void;
}

type TopCardItem = Album | Artist;

function isAlbum(item: TopCardItem): item is Album {
  return "title" in item;
}

function itemTitle(item: TopCardItem) {
  return isAlbum(item) ? item.title : item.name;
}

function TopItemsCard({ kind, period, onPeriodChange }: Props & { kind: TopCardKind }) {
  const numItems = 5;
  const args = { limit: numItems, period: isPeriod(period) ? period : undefined, page: 0 };
  const { isPending, isError, data, error } = useQuery(topCardQueryOptions(kind, args));

  const header = topConfig[kind].title;
  const chartLink = `${topConfig[kind].chartPath}?period=${period}`;

  if (isPending) {
    return <TopCardSkeleton header={header} numItems={numItems} right={topPeriodPicker(period, onPeriodChange)} />;
  }

  if (isError) {
    return (
      <div className="w-full">
        <TopHeader title={header} period={period} onPeriodChange={onPeriodChange} to={chartLink} />
        <p className="text-error">Error: {error.message}</p>
      </div>
    );
  }

  if (!data.items[0]) {
    return (
      <div className="w-full">
        <TopHeader title={header} period={period} onPeriodChange={onPeriodChange} to={chartLink} />
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  const items: Array<{ item: TopCardItem; rank: number }> = data.items;
  const first = items[0].item;
  const firstTitle = itemTitle(first);
  const firstListenText = formatPlays(first.listen_count ?? 0);

  return (
    <div className="w-full">
      <TopHeader title={header} period={period} onPeriodChange={onPeriodChange} to={chartLink} />
      <Card className="w-full">
        <div className="relative">
          {hasImage(first.image?.xl) ? (
            <img
              src={first.image?.xl}
              srcSet={`${first.image?.large} 640w, ${first.image?.xl} 1000w`}
              sizes="(max-width: 768px) 100vw, 33vw"
              style={{
                borderRadius: "var(--border-radius) var(--border-radius) 0 0",
              }}
              width={350}
              height={350}
              alt={firstTitle}
              className="w-full h-auto aspect-square object-cover"
            />
          ) : (
            <ImagePlaceholder
              alt={firstTitle}
              className="w-full aspect-square"
              style={{ borderRadius: "var(--border-radius) var(--border-radius) 0 0" }}
            />
          )}
          <div
            className="absolute inset-0 bg-linear-to-t"
            style={{
              backgroundImage: easedFadeGradient,
              borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            }}
          />
          <div className="absolute bottom-8 left-5">
            <Link to={`/${kind}/${first.id}`}>
              <h3
                className="text-3xl font-semibold line-clamp-3 wrap-anywhere text-shadow-lg"
                style={{
                  fontSize: "1.875rem",
                  fontWeight: 600,
                  textTransform: "none",
                }}
              >
                {firstTitle}
              </h3>
            </Link>
            {isAlbum(first) ? (
              <div>
                <ArtistLinks
                  artists={first.artists?.length ? [first.artists[0]] : [{ id: 0, name: "Unknown Artist" }]}
                />
                <div className="text-fg-secondary">{firstListenText}</div>
              </div>
            ) : (
              <div className="text-fg-secondary">{firstListenText}</div>
            )}
          </div>
        </div>
        <div className="flex flex-col items-start">
          {items.slice(1).map((i) => (
            <div className="px-6 pb-6" key={`top_${kind}s_card_${i.rank}_${itemTitle(i.item)}`}>
              <MediaItem
                image={i.item.image}
                size="md"
                link={`/${kind}/${i.item.id}`}
                title={itemTitle(i.item)}
                alt={itemTitle(i.item)}
                subtitle={
                  isAlbum(i.item) ? (
                    <ArtistLinks artists={i.item.artists?.length ? [i.item.artists[0]] : []} />
                  ) : undefined
                }
                meta={formatPlays(i.item.listen_count)}
              />
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}

export function TopAlbumsCard(props: Props) {
  return <TopItemsCard kind="album" {...props} />;
}

export function TopArtistsCard(props: Props) {
  return <TopItemsCard kind="artist" {...props} />;
}
