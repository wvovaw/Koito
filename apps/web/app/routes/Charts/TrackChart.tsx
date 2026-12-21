import { TopChart } from "~/features/charts";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/TrackChart";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Top Tracks - Koito", "Top Tracks - Koito", error);

export default function TrackChart(_props: Route.ComponentProps) {
  return <TopChart kind="tracks" />;
}
