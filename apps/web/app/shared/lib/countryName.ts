const legacyNames: Record<string, string> = {
  SU: "Soviet Union",
  CS: "Czechoslovakia",
  YU: "Yugoslavia",
  AN: "Netherlands Antilles",
  DD: "East Germany",
};

let regionNames: Intl.DisplayNames | undefined;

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
