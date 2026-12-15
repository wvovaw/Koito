import ChartLayout from "./ChartLayout";
import { useLoaderData, type LoaderFunctionArgs } from "react-router";
import { deleteListen, type Listen, type PaginatedResponse } from "api/api";
import { useState } from "react";
import ListensTable from "~/components/ListensTable";
import TrackMergeModal from "~/components/modals/TrackMergeModal";

export async function clientLoader({ request }: LoaderFunctionArgs) {
  const url = new URL(request.url);
  const page = url.searchParams.get("page") || "0";
  url.searchParams.set("page", page);

  const res = await fetch(
    `/apis/web/v1/listens?${url.searchParams.toString()}`,
  );
  if (!res.ok) {
    throw new Response("Failed to load top tracks", { status: 500 });
  }

  const listens: PaginatedResponse<Listen> = await res.json();
  return { listens };
}

export default function Listens() {
  const { listens: initialData } = useLoaderData<{
    listens: PaginatedResponse<Listen>;
  }>();

  // Track deleted ids instead of replacing the page payload, so pagination
  // keeps working and only the deleted listen disappears from the table.
  const [deletedIds, setDeletedIds] = useState<Set<number>>(() => new Set());
  const [mergeTrack, setMergeTrack] = useState<Listen["track"] | null>(null);

  const handleDelete = async (listen: Listen) => {
    try {
      const res = await deleteListen(listen);
      if (res.ok || (res.status >= 200 && res.status < 300)) {
        setDeletedIds((prev) => new Set(prev).add(listen.id));
      } else {
        console.error("Failed to delete listen:", res.status);
      }
    } catch (err) {
      console.error("Error deleting listen:", err);
    }
  };

  return (
    <ChartLayout
      title="Last Played"
      initialData={initialData}
      endpoint="listens"
      render={({ data, page, onNext, onPrev }) => (
        <>
        <div className="flex flex-col gap-5 text-sm md:text-[16px] w-11/12 max-w-[1000px]">
          <div className="flex gap-15 mx-auto">
            <button className="default" onClick={onPrev} disabled={page <= 1}>
              Prev
            </button>
            <button
              className="default"
              onClick={onNext}
              disabled={!data.has_next_page}
            >
              Next
            </button>
          </div>
          <div>
            <ListensTable
              listens={data.items.filter((item) => !deletedIds.has(item.id))}
              onDelete={handleDelete}
              onMerge={setMergeTrack}
            />
          </div>
          <div className="flex gap-15 mx-auto">
            <button className="default" onClick={onPrev} disabled={page <= 1}>
              Prev
            </button>
            <button
              className="default"
              onClick={onNext}
              disabled={!data.has_next_page}
            >
              Next
            </button>
          </div>
        </div>
        {mergeTrack && (
          <TrackMergeModal
            track={mergeTrack}
            onClose={() => setMergeTrack(null)}
          />
        )}
        </>
      )}
    />
  );
}
