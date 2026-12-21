import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";

import { apiClient, unwrap, type Period } from "~/shared/api/client";
import { easedFadeGradient } from "~/shared/lib/color";
import { formatPlays } from "~/shared/lib/utils";
import ArtistLinks from "~/shared/ui/ArtistLinks";
import { Card } from "~/shared/ui/Card";
import CardHeader from "~/shared/ui/CardHeader";
import MediaItem from "~/shared/ui/MediaItem";

import PeriodSelector from "./PeriodSelector";
import { TopCardSkeleton } from "./skeletons/TopCardSkeleton";

interface Props {
  period: string;
  onPeriodChange?: (period: string) => void;
}

async function getTopAlbums(args: { limit: number; period: Period; page: number }) {
  return unwrap(await apiClient.GET("/apis/web/v1/top/albums", { params: { query: args } }));
}

export default function TopAlbumsCard({ period, onPeriodChange }: Props) {
  const numItems = 5;

  const args = { limit: numItems, period: period as Period, page: 0 };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["top/albums", args],
    queryFn: () => getTopAlbums(args),
  });

  const header = "Top albums";
  const periodPicker = onPeriodChange ? (
    <PeriodSelector compact current={period} setter={onPeriodChange} disableCache />
  ) : undefined;

  if (isPending) {
    return <TopCardSkeleton header={header} numItems={numItems} right={periodPicker} />;
  } else if (isError) {
    return (
      <div className="w-[350px]">
        <CardHeader to={`/chart/top/albums?period=${period}`} isOffset right={periodPicker}>
          {header}
        </CardHeader>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  if (!data.items[0]) {
    return (
      <div className="w-[350px]">
        <CardHeader to={`/chart/top/albums?period=${period}`} isOffset right={periodPicker}>
          {header}
        </CardHeader>
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  return (
    <div className="w-full">
      <CardHeader to={`/chart/top/albums?period=${period}`} isOffset right={periodPicker}>
        {header}
      </CardHeader>
      <Card className="w-full">
        <div className="relative">
          <img
            src={data.items[0]?.item.image?.xl}
            srcSet={`${data.items[0]?.item.image?.large} 640w, ${data.items[0]?.item.image?.xl} 1000w`}
            sizes="(max-width: 768px) 100vw, 33vw"
            style={{
              borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            }}
            width={350}
            height={350}
            alt={data.items[0]?.item.title}
            className="w-full h-auto aspect-square object-cover"
          />
          <div
            className="absolute inset-0 bg-linear-to-t"
            style={{
              backgroundImage: easedFadeGradient,
              borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            }}
          />
          <div className="absolute bottom-8 left-5">
            <Link to={`/album/${data.items[0].item.id}`} className="">
              <h3
                className="text-3xl font-semibold line-clamp-3 wrap-anywhere text-shadow-lg"
                style={{
                  fontSize: "1.875rem",
                  fontWeight: 600,
                  textTransform: "none",
                }}
              >
                {data.items[0]?.item.title}
              </h3>
            </Link>
            <div>
              <ArtistLinks
                artists={
                  data.items[0]?.item.artists ? [data.items[0]?.item.artists[0]] : [{ id: 0, name: "Unknown Artist" }]
                }
              />
              <div className="color-fg-secondary">{formatPlays(data.items[0]?.item.listen_count ?? 0)}</div>
            </div>
          </div>
        </div>
        <div className="flex flex-col items-start">
          {data.items.slice(1).map((i) => (
            <div className="px-6 pb-6" key={`top_albums_card_${i.rank}_${i.item.title}`}>
              <MediaItem
                image={i.item.image}
                size="md"
                link={`/album/${i.item.id}`}
                title={i.item.title}
                alt={i.item.title}
                subtitle={<ArtistLinks artists={[i.item.artists[0]]} />}
                meta={formatPlays(i.item.listen_count)}
              />
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}
