import { RedirectsPage } from "~/features/redirects";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/RedirectsPage";

const REDIRECTS_DESCRIPTION =
  "Incoming scrobbles that match a source are saved to the target track instead. Disable a rule to pause it without deleting it.";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Redirects - Koito", REDIRECTS_DESCRIPTION, error);

export default function RedirectsRoute(_props: Route.ComponentProps) {
  return <RedirectsPage />;
}
