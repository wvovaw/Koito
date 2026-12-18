import { useMemo, useState } from "react";
import { getMapCountries, MAP_VIEW_BOX } from "~/utils/worldMap";

interface Props {
  counts: Record<string, number>;
  selected?: string | null;
  onSelect: (code: string) => void;
}

interface Tooltip {
  x: number;
  y: number;
  text: string;
}

export function artistCountLabel(count: number): string {
  return `${count} ${count === 1 ? "artist" : "artists"}`;
}

// Шкала логарифмическая: при линейной шкале одна страна с сотнями артистов
// прижимает все остальные к минимальной прозрачности.
function fillOpacityFor(count: number, max: number): number {
  if (max <= 1) return 0.45;
  const ratio = Math.log1p(count) / Math.log1p(max);
  return 0.15 + 0.85 * ratio;
}

export default function WorldMap({ counts, selected, onSelect }: Props) {
  const countries = useMemo(() => getMapCountries(), []);
  const maxCount = useMemo(
    () => Math.max(0, ...Object.values(counts)),
    [counts],
  );
  const [tooltip, setTooltip] = useState<Tooltip | null>(null);

  return (
    <div className="relative w-full">
      <svg
        viewBox={MAP_VIEW_BOX}
        className="w-full h-auto"
        aria-label="World map"
      >
        {countries.map((country) => {
          const count = counts[country.code] ?? 0;
          const hasArtists = count > 0;
          const fillOpacity = hasArtists
            ? fillOpacityFor(count, maxCount)
            : undefined;
          const isSelected = selected?.toUpperCase() === country.code;
          const label = `${country.name} — ${artistCountLabel(count)}`;

          const select = () => {
            if (hasArtists) onSelect(country.code);
          };

          return (
            <path
              key={country.code}
              d={country.path}
              fill={
                hasArtists
                  ? "var(--color-primary)"
                  : "var(--color-bg-tertiary)"
              }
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
          className="fixed z-50 pointer-events-none px-2 py-1 text-xs rounded bg-(--color-bg) text-(--color-fg) border border-(--color-bg-tertiary)"
          style={{ left: tooltip.x + 12, top: tooltip.y + 12 }}
        >
          {tooltip.text}
        </div>
      )}
    </div>
  );
}
