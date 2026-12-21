import { TopChart } from "~/features/charts";

import type { Route } from "./+types/AlbumChart";

export default function AlbumChart(_props: Route.ComponentProps) {
  return <TopChart kind="albums" />;
}
