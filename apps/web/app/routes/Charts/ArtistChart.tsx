import { TopChart } from "~/features/charts";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/ArtistChart";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Top Artists - Koito", "Top Artists - Koito", error);

export default function ArtistChart(_props: Route.ComponentProps) {
  return <TopChart kind="artists" />;
}
