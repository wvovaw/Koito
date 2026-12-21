import { useQuery } from "@tanstack/react-query";

import { apiClient, unwrap } from "~/shared/api/client";
import { formatPlays } from "~/shared/lib/utils";
import CardHeader from "~/shared/ui/CardHeader";
import MediaItem from "~/shared/ui/MediaItem";

async function getArtistAlbums(artistId: number) {
  return unwrap(
    await apiClient.GET("/apis/web/v1/top/albums", {
      params: { query: { period: "all_time", limit: 99, artist_id: artistId } },
    }),
  );
}

interface Props {
  artistId: number;
  name: string;
  period: string;
}

export default function ArtistAlbums({ artistId, name }: Props) {
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["artist-albums", artistId],
    queryFn: () => getArtistAlbums(artistId),
  });

  if (isPending) {
    return (
      <div>
        <CardHeader>Albums From This Artist</CardHeader>
        <p>Loading...</p>
      </div>
    );
  }
  if (isError) {
    return (
      <div>
        <CardHeader>Albums From This Artist</CardHeader>
        <p className="error">Error:{error.message}</p>
      </div>
    );
  }

  return (
    <div>
      <CardHeader>Albums featuring {name}</CardHeader>
      <div className="flex flex-wrap gap-8 mt-8">
        {data.items.length < 1 && "Nothing to show"}
        {data.items.map((item) => (
          <div className="w-[330px]" key={item.item.id}>
            <MediaItem
              image={item.item.image}
              size="lg"
              link={`/album/${item.item.id}`}
              alt={item.item.title}
              alignTop
              title={item.item.title}
              meta={formatPlays(item.item.listen_count)}
            />
          </div>
        ))}
      </div>
    </div>
  );
}
