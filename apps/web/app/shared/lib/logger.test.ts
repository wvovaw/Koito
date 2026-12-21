import { describe, expect, it } from "vitest";

import { addLogSink, logger, type LogEntry } from "./logger";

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
});
