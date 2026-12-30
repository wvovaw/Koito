import type { MetaFunction } from "react-router";

import { pageMeta } from "~/shared/lib/meta";

import { DedupPreviewPrototypePage } from "./PrototypeApp";

export const meta: MetaFunction = ({ error }) =>
  pageMeta("Prototype · Dedup preview - Koito", "Prototype · Dedup preview - Koito", error);

export default function DedupPreviewPrototypeRoute() {
  return <DedupPreviewPrototypePage />;
}
