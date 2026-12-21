import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import ListensTable from "~/components/ListensTable";
import TrackMergeModal from "~/components/modals/TrackMergeModal";
import { apiClient, unwrap, type Listen, type PaginatedListensResponse } from "~/shared/api/client";
import { deleteListen } from "~/shared/api/operations";
import { Pagination } from "~/shared/ui/Pagination";

import ChartLayout from "./ChartLayout";
import { type ChartQuery } from "./chartLoader";

async function fetchListens(query: ChartQuery): Promise<PaginatedListensResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/listens", { params: { query } }));
}

export default function Listens() {
  const queryClient = useQueryClient();

  // Track deleted ids instead of replacing the page payload, so pagination
  // keeps working and only the deleted listen disappears from the table.
  const [deletedIds, setDeletedIds] = useState<Set<number>>(() => new Set());
  const [mergeTrack, setMergeTrack] = useState<Listen["track"] | null>(null);

  const deleteMutation = useMutation({
    mutationFn: (listen: Listen) => deleteListen(listen.id),
    onSuccess: (_data, listen) => {
      setDeletedIds((prev) => new Set(prev).add(listen.id));
      void queryClient.invalidateQueries({ queryKey: ["listens"] });
      void queryClient.invalidateQueries({ queryKey: ["last-listens"] });
    },
    onError: (err) => {
      console.error("Error deleting listen:", err);
    },
  });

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
                onDelete={(listen) => deleteMutation.mutate(listen)}
                onMerge={setMergeTrack}
              />
            </div>
            <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
          </div>
          {mergeTrack && <TrackMergeModal track={mergeTrack} onClose={() => setMergeTrack(null)} />}
        </>
      )}
    />
  );
}
