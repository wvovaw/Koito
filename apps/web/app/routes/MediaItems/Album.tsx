import { AlbumPage, albumQueryOptions, parseMediaId } from "~/features/media";
import { pageMeta } from "~/shared/lib/meta";
import { appQueryClient } from "~/shared/providers/queryClient";

import type { Route } from "./+types/Album";

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const id = parseMediaId(params.id);
  if (id === undefined) return null;
  try {
    return await appQueryClient.ensureQueryData(albumQueryOptions(id));
  } catch {
    return null;
  }
}

export const meta: Route.MetaFunction = ({ loaderData, error }) => {
  const title = `${loaderData?.title ?? "Album"} - Koito`;
  return pageMeta(title, title, error);
};

export default function Album({ loaderData }: Route.ComponentProps) {
  return <AlbumPage initialAlbum={loaderData ?? undefined} />;
}
