// Коды ISO 3166-1, которые вышли из обращения и которые Intl переводит в
// название страны-правопреемника (SU превращается в "Russia"). Из-за этого
// под картой появлялись две ссылки с одинаковым названием.
const legacyNames: Record<string, string> = {
  SU: "Soviet Union",
  CS: "Czechoslovakia",
  YU: "Yugoslavia",
  AN: "Netherlands Antilles",
  DD: "East Germany",
};

let regionNames: Intl.DisplayNames | undefined;

// Английское название страны по коду alpha-2 или сам код, если названия нет.
export function countryName(code: string): string {
  if (code.toLowerCase() === "unknown") return "Unknown";
  const upper = code.toUpperCase();
  const legacy = legacyNames[upper];
  if (legacy) return legacy;
  try {
    regionNames ??= new Intl.DisplayNames(["en"], {
      type: "region",
      fallback: "none",
    });
    return regionNames.of(upper) ?? upper;
  } catch {
    return upper;
  }
}
