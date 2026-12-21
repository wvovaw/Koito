import { afterEach, describe, expect, it, vi } from "vitest";

import { addLogSink, logger, type LogEntry } from "./logger";

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("logger", () => {
  it("forwards entries with levels and errors to subscribed sinks", () => {
    const entries: LogEntry[] = [];
    const unsubscribe = addLogSink((entry) => entries.push(entry));
    const failure = new Error("boom");

    logger.debug("debug message");
    logger.info("info message");
    logger.warn("warn message", failure);
    logger.error("error message", failure);

    expect(entries).toEqual([
      { level: "debug", message: "debug message", error: undefined },
      { level: "info", message: "info message", error: undefined },
      { level: "warn", message: "warn message", error: failure },
      { level: "error", message: "error message", error: failure },
    ]);

    unsubscribe();
    logger.error("after unsubscribe");
    expect(entries).toHaveLength(4);
  });

  it("keeps logging when a sink throws", () => {
    const entries: LogEntry[] = [];
    const unsubscribeBad = addLogSink(() => {
      throw new Error("sink failed");
    });
    const unsubscribeGood = addLogSink((entry) => entries.push(entry));

    expect(() => logger.warn("still logged")).not.toThrow();
    expect(entries).toEqual([{ level: "warn", message: "still logged", error: undefined }]);

    unsubscribeBad();
    unsubscribeGood();
  });

  it("stays silent in test mode", () => {
    const debug = vi.spyOn(console, "debug").mockImplementation(() => {});
    const info = vi.spyOn(console, "info").mockImplementation(() => {});
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const error = vi.spyOn(console, "error").mockImplementation(() => {});

    logger.debug("debug");
    logger.info("info");
    logger.warn("warn");
    logger.error("error");

    expect(debug).not.toHaveBeenCalled();
    expect(info).not.toHaveBeenCalled();
    expect(warn).not.toHaveBeenCalled();
    expect(error).not.toHaveBeenCalled();
  });

  it("writes all levels to console in development", () => {
    vi.stubEnv("MODE", "development");
    vi.stubEnv("DEV", true);
    const debug = vi.spyOn(console, "debug").mockImplementation(() => {});
    const info = vi.spyOn(console, "info").mockImplementation(() => {});
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const failure = new Error("boom");

    logger.debug("debug");
    logger.info("info");
    logger.warn("warn");
    logger.error("error", failure);

    expect(debug).toHaveBeenCalledWith("[koito] debug");
    expect(info).toHaveBeenCalledWith("[koito] info");
    expect(warn).toHaveBeenCalledWith("[koito] warn");
    expect(error).toHaveBeenCalledWith("[koito] error", failure);
  });

  it("writes only warn and error to console in production", () => {
    vi.stubEnv("MODE", "production");
    vi.stubEnv("DEV", false);
    const debug = vi.spyOn(console, "debug").mockImplementation(() => {});
    const info = vi.spyOn(console, "info").mockImplementation(() => {});
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const failure = new Error("boom");

    logger.debug("debug");
    logger.info("info");
    logger.warn("warn", failure);
    logger.error("error", failure);

    expect(debug).not.toHaveBeenCalled();
    expect(info).not.toHaveBeenCalled();
    expect(warn).toHaveBeenCalledWith("[koito] warn", failure);
    expect(error).toHaveBeenCalledWith("[koito] error", failure);
  });
});
