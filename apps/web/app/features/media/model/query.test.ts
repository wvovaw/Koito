import { describe, expect, it } from "vitest";

import { mediaPath, parseMediaId } from "./query";

describe("media query helpers", () => {
  it.each([
    ["1", 1],
    ["20", 20],
    ["0012", 12],
    ["0", 0],
    ["-3", -3],
    ["1.5", 1.5],
    [undefined, undefined],
    ["", 0],
    ["abc", undefined],
    ["Infinity", undefined],
  ] as const)("parses route id %s", (value, expected) => {
    expect(parseMediaId(value)).toBe(expected);
  });

  it.each([
    ["Artist", 7, "/artist/7"],
    ["Album", 10, "/album/10"],
    ["Track", 20, "/track/20"],
  ] as const)("builds media paths", (type, id, expected) => {
    expect(mediaPath(type, id)).toBe(expected);
  });
});
