import { TopChart } from "~/features/charts";

import type { Route } from "./+types/TrackChart";

export default function TrackChart(_props: Route.ComponentProps) {
  return <TopChart kind="tracks" />;
}
