import { ArtistPage, artistQueryOptions, parseMediaId } from "~/features/media";
import { pageMeta } from "~/shared/lib/meta";
import { appQueryClient } from "~/shared/providers/queryClient";

import type { Route } from "./+types/Artist";

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const id = parseMediaId(params.id);
  if (id === undefined) return null;
  try {
    return await appQueryClient.ensureQueryData(artistQueryOptions(id));
  } catch {
    return null;
  }
}

export const meta: Route.MetaFunction = ({ loaderData, error }) => {
  const title = `${loaderData?.name ?? "Artist"} - Koito`;
  return pageMeta(title, title, error);
};

export default function Artist({ loaderData }: Route.ComponentProps) {
  return <ArtistPage initialArtist={loaderData ?? undefined} />;
}
