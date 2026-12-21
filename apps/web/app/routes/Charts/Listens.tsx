import { ListensPage } from "~/features/listens";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/Listens";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Last Played - Koito", "Last Played - Koito", error);

export default function Listens(_props: Route.ComponentProps) {
  return <ListensPage />;
}
