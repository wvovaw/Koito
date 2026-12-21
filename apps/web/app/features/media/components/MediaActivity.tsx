import ActivityGrid from "~/components/ActivityGrid";

import type { MediaType } from "../model/query";

interface Props {
  type: MediaType;
  id: number;
}

export function MediaActivity({ type, id }: Props) {
  return (
    <div className="flex flex-col w-full xl:w-[420px] 2xl:w-[520px] shrink-0 min-w-0">
      <ActivityGrid
        configurable
        artistId={type === "Artist" ? id : undefined}
        albumId={type === "Album" ? id : undefined}
        trackId={type === "Track" ? id : undefined}
      />
    </div>
  );
}
