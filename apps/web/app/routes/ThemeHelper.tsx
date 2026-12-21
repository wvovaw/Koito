import type { MetaFunction } from "react-router";

import { ThemeHelper } from "~/features/theme";
import { pageMeta } from "~/shared/lib/meta";

export const meta: MetaFunction = ({ error }) => pageMeta("Theme Helper - Koito", "Theme Helper - Koito", error);

export default function ThemeHelperRoute() {
  return <ThemeHelper />;
}
