import { useMemo, useState } from "react";
import { Link } from "react-router";

import type { ArtistCountriesResponse } from "~/shared/api/client";

import { countryName } from "~/shared/lib/countryName";
import { getMapCountries, MAP_VIEW_BOX } from "~/shared/lib/worldMap";

import { artistCountLabel, getExtraCountries, isUnknownCountry } from "../model/selectors";

export interface WorldMapProps {
  counts: Record<string, number>;
  mapData: ArtistCountriesResponse | null;
  selected?: string | null;
  onSelect: (code: string) => void;
  countryLink: (code: string) => string;
  onClearSearch: () => void;
}

interface Tooltip {
  x: number;
  y: number;
  text: string;
}

function fillOpacityFor(count: number, max: number): number {
  if (max <= 1) return 0.45;
  const ratio = Math.log1p(count) / Math.log1p(max);
  return 0.15 + 0.85 * ratio;
}

export default function WorldMap({ counts, mapData, selected, onSelect, countryLink, onClearSearch }: WorldMapProps) {
  const countries = useMemo(() => getMapCountries(), []);
  const maxCount = useMemo(() => Math.max(0, ...Object.values(counts)), [counts]);
  const [tooltip, setTooltip] = useState<Tooltip | null>(null);

  const shapeCodes = useMemo(() => new Set(countries.map((c) => c.code)), [countries]);
  const extraCountries = getExtraCountries(mapData, shapeCodes);
  const selectedIsUnknown = isUnknownCountry(selected ?? null);
  const unknownCount = mapData?.unknown_artist_count ?? 0;

  return (
    <>
      <div className="relative w-full">
        <svg viewBox={MAP_VIEW_BOX} className="w-full h-auto" aria-label="World map">
          {countries.map((country) => {
            const count = counts[country.code] ?? 0;
            const hasArtists = count > 0;
            const fillOpacity = hasArtists ? fillOpacityFor(count, maxCount) : undefined;
            const isSelected = selected?.toUpperCase() === country.code;
            const label = `${country.name} — ${artistCountLabel(count)}`;

            const select = () => {
              if (hasArtists) onSelect(country.code);
            };

            return (
              <path
                key={country.code}
                d={country.path}
                fill={hasArtists ? "var(--color-primary)" : "var(--color-bg-tertiary)"}
                fillOpacity={fillOpacity}
                stroke={isSelected ? "var(--color-fg)" : "var(--color-bg)"}
                strokeWidth={isSelected ? 1.5 : 0.5}
                tabIndex={hasArtists ? 0 : -1}
                role={hasArtists ? "button" : undefined}
                aria-label={label}
                className={hasArtists ? "cursor-pointer outline-none" : "outline-none"}
                onClick={select}
                onKeyDown={(e) => {
                  if (hasArtists && (e.key === "Enter" || e.key === " ")) {
                    e.preventDefault();
                    onSelect(country.code);
                  }
                }}
                onMouseMove={(e) => {
                  if (!hasArtists) return;
                  setTooltip({ x: e.clientX, y: e.clientY, text: label });
                }}
                onMouseLeave={() => setTooltip(null)}
              />
            );
          })}
        </svg>
        {tooltip && (
          <div
            className="fixed z-50 pointer-events-none px-2 py-1 text-xs rounded bg-bg text-fg border border-border"
            style={{ left: tooltip.x + 12, top: tooltip.y + 12 }}
          >
            {tooltip.text}
          </div>
        )}
      </div>
      <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm md:text-[16px]">
        <button
          type="button"
          onClick={() => onSelect("unknown")}
          className={`underline ${selectedIsUnknown ? "text-primary" : ""}`}
        >
          Unknown — {artistCountLabel(unknownCount)}
        </button>
        <Link to="/artists/unresolved" className="underline text-fg-secondary hover:text-fg">
          Review unknown artists
        </Link>
        {extraCountries.map((c) => (
          <Link
            key={c.country}
            to={countryLink(c.country)}
            onClick={onClearSearch}
            className="underline text-fg-secondary hover:text-fg"
          >
            {countryName(c.country)} — {artistCountLabel(c.artist_count)}
          </Link>
        ))}
      </div>
    </>
  );
}
