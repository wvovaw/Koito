import type { PaginatedArtistsResponse } from "~/shared/api/client";

import TopItemList from "~/components/TopItemList";
import { Pagination } from "~/shared/ui/Pagination";

import { artistCountLabel } from "../model/selectors";

interface Props {
  selectedName: string;
  selectedCount: number;
  search: string;
  onSearchChange: (search: string) => void;
  errorMessage: string | null;
  artistsData: PaginatedArtistsResponse | null;
  currentPage: number;
  onPage: (page: number) => void;
}

export default function CountryArtistsSection({
  selectedName,
  selectedCount,
  search,
  onSearchChange,
  errorMessage,
  artistsData,
  currentPage,
  onPage,
}: Props) {
  return (
    <div className="mt-8 flex flex-col gap-4 text-sm md:text-[16px] w-full max-w-[1000px]">
      <h2>
        {selectedName} — {artistCountLabel(selectedCount)}
      </h2>
      <input
        type="text"
        aria-label="Search artists"
        value={search}
        onChange={(e) => onSearchChange(e.target.value)}
        placeholder="Search artists"
        className="px-3 py-2 rounded border border-(--color-bg-tertiary) bg-(--color-bg) w-full sm:w-80"
      />
      {errorMessage !== null && <p className="error">Error: {errorMessage}</p>}
      {artistsData && (
        <div className="flex flex-col gap-5 w-full">
          <Pagination
            page={currentPage}
            hasNextPage={artistsData.has_next_page}
            onPrev={() => onPage(currentPage - 1)}
            onNext={() => onPage(currentPage + 1)}
          />
          <TopItemList ranked separators data={artistsData} className="w-full" type="artist" slug="" />
          <Pagination
            page={currentPage}
            hasNextPage={artistsData.has_next_page}
            onPrev={() => onPage(currentPage - 1)}
            onNext={() => onPage(currentPage + 1)}
          />
        </div>
      )}
    </div>
  );
}
