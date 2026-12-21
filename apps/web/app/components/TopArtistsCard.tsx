import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";

import { apiClient, unwrap, type Period } from "~/shared/api/client";
import { easedFadeGradient } from "~/shared/lib/color";
import { formatPlays } from "~/shared/lib/utils";
import { Card } from "~/shared/ui/Card";
import CardHeader from "~/shared/ui/CardHeader";
import MediaItem from "~/shared/ui/MediaItem";

import PeriodSelector from "./PeriodSelector";
import { TopCardSkeleton } from "./skeletons/TopCardSkeleton";

interface Props {
  period: string;
  onPeriodChange?: (period: string) => void;
}

async function getTopArtists(args: { limit: number; period: Period; page: number }) {
  return unwrap(await apiClient.GET("/apis/web/v1/top/artists", { params: { query: args } }));
}

export default function TopArtistsCard({ period, onPeriodChange }: Props) {
  const numItems = 5;

  const args = { limit: numItems, period: period as Period, page: 0 };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["top/artists", args],
    queryFn: () => getTopArtists(args),
  });

  const header = "Top artists";
  const periodPicker = onPeriodChange ? (
    <PeriodSelector compact current={period} setter={onPeriodChange} disableCache />
  ) : undefined;

  if (isPending) {
    return <TopCardSkeleton header={header} numItems={numItems} right={periodPicker} />;
  } else if (isError) {
    return (
      <div className="w-[300px]">
        <CardHeader to={`/chart/top/artists?period=${period}`} isOffset right={periodPicker}>
          {header}
        </CardHeader>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  if (!data.items[0]) {
    return (
      <div className="w-[348px]">
        <CardHeader to={`/chart/top/artists?period=${period}`} isOffset right={periodPicker}>
          {header}
        </CardHeader>
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  return (
    <div className="w-full">
      <CardHeader to={`/chart/top/artists?period=${period}`} isOffset right={periodPicker}>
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
            alt={data.items[0]?.item.name}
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
            <Link to={`/artist/${data.items[0].item.id}`}>
              <h3
                className="text-3xl font-semibold line-clamp-3 wrap-anywhere text-shadow-lg"
                style={{
                  fontSize: "1.875rem",
                  fontWeight: 600,
                  textTransform: "none",
                }}
              >
                {data.items[0]?.item.name}
              </h3>
            </Link>
            <div className="color-fg-secondary">{formatPlays(data.items[0]?.item.listen_count ?? 0)}</div>
          </div>
        </div>
        <div className="flex flex-col items-start">
          {data.items.slice(1).map((i) => (
            <div className="px-6 pb-6" key={`top_artists_card_${i.rank}_${i.item.name}`}>
              <MediaItem
                image={i.item.image}
                size="md"
                link={`/artist/${i.item.id}`}
                alt={i.item.name}
                title={i.item.name}
                meta={formatPlays(i.item.listen_count)}
              />
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}
