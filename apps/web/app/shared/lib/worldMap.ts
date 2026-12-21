import type { GeometryCollection, Topology } from "topojson-specification";

import { geoNaturalEarth1, geoPath } from "d3-geo";
import { feature } from "topojson-client";
import worldData from "world-atlas/countries-110m.json";

import isoCodesData from "~/data/iso3166-numeric-to-alpha2.json";

export interface MapCountry {
  code: string; // ISO 3166-1 alpha-2
  name: string; // английское название из world-atlas (properties.name)
  path: string; // атрибут d для SVG path, система координат viewBox "0 0 960 500"
}

export const MAP_VIEW_BOX = "0 0 960 500";

const isoCodes: Record<string, string> = isoCodesData;

type WorldTopology = Topology<{
  countries: GeometryCollection<{ name: string }>;
}>;

function isWorldTopology(value: unknown): value is WorldTopology {
  return (
    typeof value === "object" &&
    value !== null &&
    "objects" in value &&
    typeof value.objects === "object" &&
    value.objects !== null &&
    "countries" in value.objects
  );
}

if (!isWorldTopology(worldData)) {
  throw new Error("Invalid world-atlas topology");
}

const world: WorldTopology = worldData;

let cachedCountries: MapCountry[] | undefined;

// Чистая функция: не обращается к window и document, безопасна при SSR.
export function getMapCountries(): MapCountry[] {
  if (cachedCountries) return cachedCountries;

  const path = geoPath(geoNaturalEarth1());
  const collection = feature(world, world.objects.countries);
  const countries: MapCountry[] = [];

  for (const shape of collection.features) {
    if (shape.id === undefined || shape.id === null) continue;
    const code = isoCodes[String(shape.id).padStart(3, "0")];
    if (!code) continue;
    const d = path(shape);
    if (!d) continue;
    countries.push({ code, name: shape.properties?.name ?? "", path: d });
  }

  cachedCountries = countries;
  return countries;
}
