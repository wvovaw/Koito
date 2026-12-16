import {
  apiFetch,
  type PaginatedResponse,
  type Ranked,
  type Album,
} from "api/api";
import { useQuery } from "@tanstack/react-query";
import CardHeader from "./primitives/CardHeader";
import ArtistLinks from "./ArtistLinks";
import MediaItem from "./primitives/MediaItem";
import { Link } from "react-router";
import { TopCardSkeleton } from "./skeletons/TopCardSkeleton";
import PeriodSelector from "./PeriodSelector";
import { formatPlays } from "~/utils/utils";

interface Props {
  period: string;
  onPeriodChange?: (period: string) => void;
}

const getTopAlbums = (args: { limit: number; period: string; page: number }) =>
  apiFetch<PaginatedResponse<Ranked<Album>>>("/apis/web/v1/top/albums", args);

export default function TopAlbumsCard({ period, onPeriodChange }: Props) {
  const numItems = 5;

  const args = { limit: numItems, period: period, page: 0 };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["top/albums", args],
    queryFn: () => getTopAlbums(args),
  });

  const header = "Top albums";
  const periodPicker = onPeriodChange ? (
    <PeriodSelector
      compact
      current={period}
      setter={onPeriodChange}
      disableCache
    />
  ) : undefined;

  if (isPending) {
    return (
      <TopCardSkeleton header={header} numItems={numItems} right={periodPicker} />
    );
  } else if (isError) {
    return (
      <div className="w-[350px]">
        <CardHeader
          to={`/chart/top/albums?period=${period}`}
          isOffset
          right={periodPicker}
        >
          {header}
        </CardHeader>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  if (!data.items[0]) {
    return (
      <div className="w-[350px]">
        <CardHeader
          to={`/chart/top/albums?period=${period}`}
          isOffset
          right={periodPicker}
        >
          {header}
        </CardHeader>
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  return (
    <div className="w-full">
      <CardHeader
        to={`/chart/top/albums?period=${period}`}
        isOffset
        right={periodPicker}
      >
        {header}
      </CardHeader>
      <div className="w-full card">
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
              // eased with https://larsenwork.com/easing-gradients/
              backgroundImage: `linear-gradient(to top,
              var(--color-bg-secondary) 0%,
              color-mix(in srgb, var(--color-bg-secondary) 99%, transparent) 5%,
              color-mix(in srgb, var(--color-bg-secondary) 95%, transparent) 12%,
              color-mix(in srgb, var(--color-bg-secondary) 86%, transparent) 20%,
              color-mix(in srgb, var(--color-bg-secondary) 72%, transparent) 28%,
              color-mix(in srgb, var(--color-bg-secondary) 55%, transparent) 36%,
              color-mix(in srgb, var(--color-bg-secondary) 37%, transparent) 44%,
              color-mix(in srgb, var(--color-bg-secondary) 22%, transparent) 51%,
              color-mix(in srgb, var(--color-bg-secondary) 11%, transparent) 57%,
              color-mix(in srgb, var(--color-bg-secondary) 4%, transparent) 61%,
              color-mix(in srgb, var(--color-bg-secondary) 1%, transparent) 63.5%,
              transparent 65%
              )`,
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
                  data.items[0]?.item.artists
                    ? [data.items[0]?.item.artists[0]]
                    : [{ id: 0, name: "Unknown Artist" }]
                }
              />
              <div className="color-fg-secondary">
                {formatPlays(data.items[0]?.item.listen_count ?? 0)}
              </div>
            </div>
          </div>
        </div>
        <div className="flex flex-col items-start">
          {data.items.slice(1).map((i) => (
            <div
              className="px-6 pb-6"
              key={`top_albums_card_${i.rank}_${i.item.title}`}
            >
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
      </div>
    </div>
  );
}
