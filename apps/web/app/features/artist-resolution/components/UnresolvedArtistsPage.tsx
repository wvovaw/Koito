import { useQuery } from "@tanstack/react-query";
import { Search, SearchX } from "lucide-react";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router";

import type { Artist, SimpleArtist } from "~/shared/api/client";

import { Card } from "~/shared/ui/Card";
import { Skeleton } from "~/shared/ui/Skeleton";

import { useMergeArtist, useUpdateArtistMbid } from "../api/mutations";
import { unresolvedArtistsQueryOptions } from "../api/queries";
import {
  clearFilterSearchParams,
  formatArtistCount,
  normalizePage,
  parseArtistMbidConflict,
  parseReasonFilter,
  REASON_FILTER_OPTIONS,
  UNRESOLVED_PAGE_SIZE,
  withPageSearchParams,
  withReasonSearchParams,
  withSearchQueryParams,
  type ConflictMergeDirection,
  type UnresolvedReasonFilter,
} from "../model/unresolved";
import { UnresolvedArtistDossier } from "./UnresolvedArtistDossier";

const SKELETON_KEYS = ["loading-1", "loading-2", "loading-3"];

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function buildPageUrl(pathname: string, params: URLSearchParams): string {
  const query = params.toString();
  return query ? `${pathname}?${query}` : pathname;
}

export function UnresolvedArtistsPage() {
  const location = useLocation();
  const navigate = useNavigate();
  const currentParams = new URLSearchParams(location.search);

  const qParam = currentParams.get("q") ?? "";
  const reason = parseReasonFilter(currentParams.get("reason"));
  const currentPage = normalizePage(currentParams.get("page"));

  const syncKey = qParam;
  const [searchState, setSearchState] = useState({ key: syncKey, value: qParam });
  if (searchState.key !== syncKey) {
    setSearchState({ key: syncKey, value: qParam });
  }
  const search = searchState.value;
  const setSearch = (value: string) => setSearchState((state) => ({ ...state, value }));

  const [openId, setOpenId] = useState<number | null>(null);
  const [notice, setNotice] = useState("");
  const [conflict, setConflict] = useState<{
    artistId: number;
    existing: SimpleArtist;
    declined: boolean;
  } | null>(null);

  const artistsQuery = useQuery(
    unresolvedArtistsQueryOptions({
      q: qParam,
      reason,
      page: currentPage,
      limit: UNRESOLVED_PAGE_SIZE,
    }),
  );
  const updateMutation = useUpdateArtistMbid();
  const mergeMutation = useMergeArtist();

  const navigateWithParams = (params: URLSearchParams) => {
    navigate(buildPageUrl(location.pathname, params), { replace: false });
  };

  useEffect(() => {
    if (search === qParam) return;
    const timer = setTimeout(() => {
      const nextParams = withSearchQueryParams(new URLSearchParams(location.search), search);
      navigate(buildPageUrl(location.pathname, nextParams), { replace: false });
    }, 300);
    return () => clearTimeout(timer);
  }, [search, qParam, location.search, location.pathname, navigate]);

  const items = artistsQuery.data?.items ?? [];
  const total = artistsQuery.data?.total_record_count ?? 0;
  const hasFilters = qParam.trim() !== "" || reason !== "all";
  const pendingId = updateMutation.isPending ? updateMutation.variables?.id : undefined;
  const pendingMbid = updateMutation.isPending ? updateMutation.variables?.mbid : undefined;
  const errorId = updateMutation.isError && updateMutation.variables ? updateMutation.variables.id : undefined;

  const selectReason = (nextReason: UnresolvedReasonFilter) => {
    setNotice("");
    setConflict(null);
    updateMutation.reset();
    mergeMutation.reset();
    const nextParams = withReasonSearchParams(new URLSearchParams(location.search), nextReason);
    navigateWithParams(nextParams);
  };

  const clearFilters = () => {
    setNotice("");
    setConflict(null);
    updateMutation.reset();
    mergeMutation.reset();
    setSearch("");
    navigateWithParams(clearFilterSearchParams(new URLSearchParams(location.search)));
  };

  const setPage = (nextPage: number) => {
    setNotice("");
    setConflict(null);
    mergeMutation.reset();
    const nextParams = withPageSearchParams(new URLSearchParams(location.search), nextPage);
    navigateWithParams(nextParams);
  };

  const toggleArtist = (id: number) => {
    setNotice("");
    setConflict(null);
    updateMutation.reset();
    mergeMutation.reset();
    setOpenId((current) => (current === id ? null : id));
  };

  const saveMbid = (artist: Artist, mbid: string) => {
    setNotice("");
    setConflict(null);
    mergeMutation.reset();
    updateMutation.mutate(
      { id: artist.id, mbid },
      {
        onSuccess: () => {
          setNotice(`Saved MusicBrainz ID for ${artist.name}.`);
          setOpenId(null);
        },
        onError: (error) => {
          const existing = parseArtistMbidConflict(error);
          if (existing) {
            setConflict({ artistId: artist.id, existing, declined: false });
          }
        },
      },
    );
  };

  const confirmMerge = (artist: Artist, direction: ConflictMergeDirection) => {
    if (!conflict) return;
    const { artistId, existing } = conflict;
    const mergeIntoCurrent = direction === "existing-into-current";
    const fromId = mergeIntoCurrent ? existing.id : artistId;
    const toId = mergeIntoCurrent ? artistId : existing.id;
    const fromName = mergeIntoCurrent ? existing.name : artist.name;
    const toName = mergeIntoCurrent ? artist.name : existing.name;
    setNotice("");
    mergeMutation.mutate(
      { fromId, toId, transferMbid: mergeIntoCurrent },
      {
        onSuccess: () => {
          setConflict(null);
          setOpenId(null);
          setNotice(`Merged ${fromName} into ${toName}.`);
        },
      },
    );
  };

  const declineConflict = () => {
    setConflict((current) => (current ? { ...current, declined: true } : null));
    updateMutation.reset();
    mergeMutation.reset();
  };

  return (
    <main className="w-full min-h-screen">
      <div className="mx-auto w-19/20 max-w-[720px] pt-6 sm:pt-8 pb-16">
        <header className="text-center">
          <h1 className="font-semibold" style={{ fontSize: "clamp(1.5rem, 2.5vw, 1.875rem)", lineHeight: 1.25 }}>
            Unknown artists
          </h1>
          <p className="mx-auto mt-1.5 max-w-md text-xs text-fg-secondary sm:text-sm">
            Artists whose MusicBrainz ID or country could not be resolved automatically. Sorted by plays, highest first.
          </p>
        </header>

        <div className="mt-4 flex flex-col gap-2">
          <label className="relative block">
            <span className="sr-only">Search artists by name</span>
            <Search
              size={15}
              className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-fg-tertiary"
            />
            <input
              type="text"
              value={search}
              onChange={(event) => {
                setNotice("");
                setSearch(event.target.value);
              }}
              placeholder="Search artists by name"
              className="h-9 w-full rounded-lg border border-border bg-bg-secondary pl-9 pr-3 text-sm text-fg placeholder:text-fg-tertiary"
            />
          </label>
          <div className="flex flex-wrap items-center justify-center gap-1.5">
            {REASON_FILTER_OPTIONS.map((option) => (
              <button
                key={option.key}
                type="button"
                aria-pressed={reason === option.key}
                onClick={() => selectReason(option.key)}
                className={`inline-flex items-center rounded-full border px-2.5 py-1 text-xs transition-colors ${
                  reason === option.key
                    ? "border-fg-tertiary bg-bg-tertiary text-fg"
                    : "border-border bg-bg-secondary text-fg-secondary hover:border-fg-tertiary hover:text-fg"
                }`}
              >
                {option.label}
              </button>
            ))}
            {!artistsQuery.isError && artistsQuery.data && (
              <span className="ml-1 text-[11px] text-fg-tertiary">{formatArtistCount(total)}</span>
            )}
          </div>
          {notice && (
            <p role="status" className="text-center text-xs text-success sm:text-sm">
              {notice}
            </p>
          )}
        </div>

        <div className="mt-4 flex flex-col gap-2">
          {artistsQuery.isPending && (
            <div aria-label="Loading artists" className="flex flex-col gap-2">
              {SKELETON_KEYS.map((key) => (
                <Skeleton key={key} className="h-14 w-full border border-border" />
              ))}
            </div>
          )}

          {artistsQuery.isError && (
            <Card className="flex flex-wrap items-center justify-between gap-3 p-3">
              <p className="text-xs text-error sm:text-sm">Error: {artistsQuery.error.message}</p>
              <button
                type="button"
                onClick={() => void artistsQuery.refetch()}
                className="h-7 rounded-md border border-border px-2.5 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg"
              >
                Retry
              </button>
            </Card>
          )}

          {!artistsQuery.isPending && !artistsQuery.isError && items.length === 0 && (
            <Card className="flex flex-col items-center gap-1.5 px-4 py-8 text-center">
              <SearchX size={20} className="text-fg-tertiary" />
              {hasFilters ? (
                <>
                  <p className="text-sm font-medium">No artists match these filters.</p>
                  <p className="text-xs text-fg-secondary">Try a different name or reason.</p>
                  <button
                    type="button"
                    onClick={clearFilters}
                    className="mt-1 rounded-md border border-border px-2.5 py-1 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg"
                  >
                    Clear filters
                  </button>
                </>
              ) : (
                <>
                  <p className="text-sm font-medium">No unknown artists</p>
                  <p className="text-xs text-fg-secondary">Every artist has a MusicBrainz ID and country.</p>
                </>
              )}
            </Card>
          )}

          {!artistsQuery.isPending && !artistsQuery.isError && items.length > 0 && (
            <>
              <div className="flex flex-col gap-2">
                {items.map(({ item: artist }) => {
                  const artistConflict = conflict?.artistId === artist.id ? conflict : null;
                  const mergingDirection =
                    artistConflict && mergeMutation.isPending
                      ? mergeMutation.variables?.transferMbid
                        ? "existing-into-current"
                        : "current-into-existing"
                      : null;
                  return (
                    <UnresolvedArtistDossier
                      key={artist.id}
                      artist={artist}
                      isOpen={openId === artist.id}
                      saving={pendingId === artist.id}
                      savingMbid={pendingId === artist.id ? (pendingMbid ?? null) : null}
                      error={artistConflict || errorId !== artist.id ? null : errorMessage(updateMutation.error)}
                      conflict={artistConflict}
                      merging={mergingDirection}
                      mergeError={artistConflict && mergeMutation.isError ? errorMessage(mergeMutation.error) : null}
                      onConfirmMerge={(direction) => confirmMerge(artist, direction)}
                      onCancelConflict={declineConflict}
                      onToggle={() => toggleArtist(artist.id)}
                      onSave={(mbid) => saveMbid(artist, mbid)}
                    />
                  );
                })}
              </div>
              <nav aria-label="Pagination" className="flex items-center justify-center gap-2 pt-1">
                <button
                  type="button"
                  onClick={() => setPage(currentPage - 1)}
                  disabled={currentPage <= 1}
                  className="h-7 rounded-md border border-border px-2.5 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg disabled:opacity-50 disabled:hover:border-border disabled:hover:text-fg-secondary"
                >
                  Prev
                </button>
                <button
                  type="button"
                  onClick={() => setPage(currentPage + 1)}
                  disabled={!artistsQuery.data?.has_next_page}
                  className="h-7 rounded-md border border-border px-2.5 text-xs text-fg-secondary transition-colors hover:border-fg-tertiary hover:text-fg disabled:opacity-50 disabled:hover:border-border disabled:hover:text-fg-secondary"
                >
                  Next
                </button>
              </nav>
            </>
          )}
        </div>
      </div>
    </main>
  );
}
