import { UnresolvedArtistsPage } from "~/features/artist-resolution";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/UnresolvedArtistsPage";

const DESCRIPTION = "Artists whose MusicBrainz ID or country could not be resolved automatically.";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Unknown artists - Koito", DESCRIPTION, error);

export default function UnresolvedArtistsRoute(_props: Route.ComponentProps) {
  return <UnresolvedArtistsPage />;
}
