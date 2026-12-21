import { TopChart } from "~/features/charts";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/AlbumChart";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Top Albums - Koito", "Top Albums - Koito", error);

export default function AlbumChart(_props: Route.ComponentProps) {
  return <TopChart kind="albums" />;
}
