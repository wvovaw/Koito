import { TopChart } from "~/features/charts";

import type { Route } from "./+types/ArtistChart";

export default function ArtistChart(_props: Route.ComponentProps) {
  return <TopChart kind="artists" />;
}
