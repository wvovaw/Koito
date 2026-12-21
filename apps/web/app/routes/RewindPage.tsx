import { formatRewindTitle, parseParams, RewindPage } from "~/features/rewind";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/RewindPage";

export const meta: Route.MetaFunction = ({ location, error }) => {
  const { year, month } = parseParams(new URLSearchParams(location.search));
  const title = `${formatRewindTitle(year, month)} - Koito`;
  return pageMeta(title, title, error);
};

export default function RewindRoute(_props: Route.ComponentProps) {
  return <RewindPage />;
}
