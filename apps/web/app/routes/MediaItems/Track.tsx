import { TrackPage, trackQueryOptions, parseMediaId } from "~/features/media";
import { pageMeta } from "~/shared/lib/meta";
import { appQueryClient } from "~/shared/providers/queryClient";

import type { Route } from "./+types/Track";

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const id = parseMediaId(params.id);
  if (id === undefined) return null;
  try {
    return await appQueryClient.ensureQueryData(trackQueryOptions(id));
  } catch {
    return null;
  }
}

export const meta: Route.MetaFunction = ({ loaderData, error }) => {
  const title = `${loaderData?.title ?? "Track"} - Koito`;
  return pageMeta(title, title, error);
};

export default function Track({ loaderData }: Route.ComponentProps) {
  return <TrackPage initialTrack={loaderData ?? undefined} />;
}
