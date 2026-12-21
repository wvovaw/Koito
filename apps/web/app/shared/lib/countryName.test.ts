import { describe, expect, it } from "vitest";

import { countryName } from "./countryName";

describe("countryName", () => {
  it.each(["unknown", "Unknown", "UNKNOWN"])("returns Unknown for %s", (code) => {
    expect(countryName(code)).toBe("Unknown");
  });

  it.each([
    ["SU", "Soviet Union"],
    ["CS", "Czechoslovakia"],
    ["YU", "Yugoslavia"],
    ["AN", "Netherlands Antilles"],
    ["DD", "East Germany"],
    ["su", "Soviet Union"],
  ])("maps legacy code %s to %s", (code, expected) => {
    expect(countryName(code)).toBe(expected);
  });

  it.each([
    ["US", "United States"],
    ["us", "United States"],
    ["DE", "Germany"],
  ])("returns the English name for %s", (code, expected) => {
    expect(countryName(code)).toBe(expected);
  });

  it("falls back to the uppercased code for unknown or invalid codes", () => {
    expect(countryName("xq")).toBe("XQ");
    expect(() => countryName("not-a-code")).not.toThrow();
    expect(countryName("not-a-code")).toBe("NOT-A-CODE");
    expect(countryName("")).toBe("");
  });
});
