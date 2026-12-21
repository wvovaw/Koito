import { afterEach, describe, expect, it, vi } from "vitest";

import { initTimezoneCookie } from "./tz";

function clearTimezoneCookie() {
  document.cookie = "tz=; Path=/; Max-Age=0";
}

function mockResolvedTimeZone(timeZone: string) {
  const resolved = new Intl.DateTimeFormat().resolvedOptions();
  return vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({ ...resolved, timeZone });
}

afterEach(clearTimezoneCookie);

describe("initTimezoneCookie", () => {
  it("sets a persistent cookie with the browser timezone", () => {
    mockResolvedTimeZone("Europe/Moscow");

    initTimezoneCookie();

    expect(document.cookie).toContain("tz=Europe/Moscow");
  });

  it("keeps an existing timezone cookie untouched", () => {
    document.cookie = "tz=Asia/Tokyo; Path=/";
    const resolvedOptions = mockResolvedTimeZone("Europe/Moscow");

    initTimezoneCookie();

    expect(document.cookie).toBe("tz=Asia/Tokyo");
    expect(resolvedOptions).not.toHaveBeenCalled();
  });

  it("does not write a cookie when the timezone is unavailable", () => {
    mockResolvedTimeZone("");

    initTimezoneCookie();

    expect(document.cookie).not.toContain("tz=");
  });

  it("does nothing during server-side rendering without a window", () => {
    const originalWindow = globalThis.window;
    vi.stubGlobal("window", undefined);
    try {
      expect(() => initTimezoneCookie()).not.toThrow();
    } finally {
      vi.stubGlobal("window", originalWindow);
    }
  });
});
