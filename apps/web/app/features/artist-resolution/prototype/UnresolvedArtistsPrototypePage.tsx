import { Search, SearchX } from "lucide-react";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router";

import { Card } from "~/shared/ui/Card";

import { UnresolvedArtistDossier } from "../components/UnresolvedArtistDossier";
import {
  clearFilterSearchParams,
  formatArtistCount,
  parseReasonFilter,
  REASON_FILTER_OPTIONS,
  withReasonSearchParams,
  withSearchQueryParams,
  type UnresolvedReasonFilter,
} from "../model/unresolved";
import { PrototypeCandidateDossier } from "./PrototypeCandidateDossier";
import {
  PROTOTYPE_ARTISTS,
  parsePrototypeVariant,
  type PrototypeArtist,
  type PrototypeCandidate,
  type PrototypeChoice,
} from "./prototypeData";
import { PrototypeSwitcher } from "./PrototypeSwitcher";

function buildPageUrl(pathname: string, params: URLSearchParams): string {
  const query = params.toString();
  return query ? `${pathname}?${query}` : pathname;
}

export function UnresolvedArtistsPrototypePage() {
  const location = useLocation();
  const navigate = useNavigate();
  const currentParams = new URLSearchParams(location.search);

  const qParam = currentParams.get("q") ?? "";
  const reason = parseReasonFilter(currentParams.get("reason"));
  const variant = parsePrototypeVariant(currentParams.get("variant"));

  const syncKey = qParam;
  const [searchState, setSearchState] = useState({ key: syncKey, value: qParam });
  if (searchState.key !== syncKey) {
    setSearchState({ key: syncKey, value: qParam });
  }
  const search = searchState.value;
  const setSearch = (value: string) => setSearchState((state) => ({ ...state, value }));

  const [openId, setOpenId] = useState<number | null>(
    PROTOTYPE_ARTISTS.find((artist) => artist.candidates)?.id ?? null,
  );
  const [notice, setNotice] = useState("");
  const [choices, setChoices] = useState<Record<number, PrototypeChoice>>({});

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

  const normalizedQuery = qParam.trim().toLowerCase();
  const items = PROTOTYPE_ARTISTS.filter((artist) => {
    if (reason !== "all" && artist.resolution_reason !== reason) return false;
    return normalizedQuery === "" || artist.name.toLowerCase().includes(normalizedQuery);
  });
  const total = items.length;
  const hasFilters = qParam.trim() !== "" || reason !== "all";

  const selectReason = (nextReason: UnresolvedReasonFilter) => {
    setNotice("");
    const nextParams = withReasonSearchParams(new URLSearchParams(location.search), nextReason);
    navigateWithParams(nextParams);
  };

  const clearFilters = () => {
    setNotice("");
    setSearch("");
    navigateWithParams(clearFilterSearchParams(new URLSearchParams(location.search)));
  };

  const toggleArtist = (id: number) => {
    setNotice("");
    setOpenId((current) => (current === id ? null : id));
  };

  const chooseCandidate = (artist: PrototypeArtist, candidate: PrototypeCandidate) => {
    setChoices((current) => ({
      ...current,
      [artist.id]: {
        mbid: candidate.mbid,
        label: candidate.disambiguation || candidate.name,
        country: candidate.country,
        candidate,
      },
    }));
    setNotice(`Saved MusicBrainz ID for ${artist.name}.`);
  };

  const chooseManual = (artist: PrototypeArtist, mbid: string) => {
    setChoices((current) => ({
      ...current,
      [artist.id]: { mbid, label: "Manual MusicBrainz ID", country: null },
    }));
    setNotice(`Saved MusicBrainz ID for ${artist.name}.`);
  };

  return (
    <main className="w-full min-h-screen">
      <div className="mx-auto w-19/20 max-w-[720px] pt-6 sm:pt-8 pb-24">
        <header className="text-center">
          <div className="mb-2 inline-flex items-center gap-1.5 rounded-full border border-warning/50 bg-warning/10 px-2 py-0.5 text-[10px] font-medium uppercase tracking-wide text-warning">
            Prototype · mock data
          </div>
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
            <span className="ml-1 text-[11px] text-fg-tertiary">{formatArtistCount(total)}</span>
          </div>
          {notice && (
            <p role="status" className="text-center text-xs text-success sm:text-sm">
              {notice}
            </p>
          )}
        </div>

        <div className="mt-4 flex flex-col gap-2">
          {items.length === 0 && (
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

          {items.length > 0 && (
            <div className="flex flex-col gap-2">
              {items.map((artist) =>
                artist.candidates && artist.candidates.length > 0 ? (
                  <PrototypeCandidateDossier
                    key={artist.id}
                    artist={artist}
                    isOpen={openId === artist.id}
                    variant={variant}
                    chosen={choices[artist.id] ?? null}
                    onToggle={() => toggleArtist(artist.id)}
                    onChoose={(candidate) => chooseCandidate(artist, candidate)}
                    onChooseManual={(mbid) => chooseManual(artist, mbid)}
                  />
                ) : (
                  <UnresolvedArtistDossier
                    key={artist.id}
                    artist={artist}
                    isOpen={openId === artist.id}
                    saving={false}
                    error={null}
                    onToggle={() => toggleArtist(artist.id)}
                    onSave={(mbid) => chooseManual(artist, mbid)}
                  />
                ),
              )}
            </div>
          )}
        </div>
      </div>

      <PrototypeSwitcher variant={variant} />
    </main>
  );
}
