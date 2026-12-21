import { WorldMapPage } from "~/features/world-map";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/WorldMapPage";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("World Map - Koito", "World Map - Koito", error);

export default function WorldMapRoute(_props: Route.ComponentProps) {
  return <WorldMapPage />;
}
