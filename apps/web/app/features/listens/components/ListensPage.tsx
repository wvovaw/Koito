import { lazy, useState } from "react";

import type { Listen } from "~/shared/api/client";

import { ChartLayout } from "~/features/charts";
import { LazyBoundary } from "~/shared/ui/LazyBoundary";
import { Pagination } from "~/shared/ui/Pagination";

import { useDeleteListen } from "../api/mutations";
import { fetchListens } from "../api/queries";
import ListensTable from "./ListensTable";
const TrackMergeModal = lazy(() => import("./TrackMergeModal"));

export function ListensPage() {
  const { deletedIds, deleteListen } = useDeleteListen();
  const [mergeTrack, setMergeTrack] = useState<Listen["track"] | null>(null);

  return (
    <ChartLayout<Listen>
      title="Last Played"
      endpoint="listens"
      fetchPage={fetchListens}
      render={({ data, page, onNext, onPrev }) => (
        <>
          <div className="flex flex-col gap-5 text-sm md:text-[16px] w-11/12 max-w-[1000px]">
            <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
            <div>
              <ListensTable
                listens={data.items.filter((item) => !deletedIds.has(item.id))}
                onDelete={deleteListen}
                onMerge={setMergeTrack}
              />
            </div>
            <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
          </div>
          {mergeTrack && (
            <LazyBoundary fallback={null}>
              <TrackMergeModal track={mergeTrack} onClose={() => setMergeTrack(null)} />
            </LazyBoundary>
          )}
        </>
      )}
    />
  );
}
