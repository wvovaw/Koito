export type LogLevel = "debug" | "info" | "warn" | "error";

export interface LogEntry {
  level: LogLevel;
  message: string;
  error?: unknown;
}

export type LogSink = (entry: LogEntry) => void;

const sinks = new Set<LogSink>();

function defaultSink(entry: LogEntry): void {
  if (import.meta.env.MODE === "test") {
    return;
  }
  if ((entry.level === "debug" || entry.level === "info") && !import.meta.env.DEV) {
    return;
  }
  const message = `[koito] ${entry.message}`;
  const args = entry.error === undefined ? [message] : [message, entry.error];
  switch (entry.level) {
    case "debug":
      console.debug(...args);
      break;
    case "info":
      console.info(...args);
      break;
    case "warn":
      console.warn(...args);
      break;
    case "error":
      console.error(...args);
      break;
  }
}

sinks.add(defaultSink);

export function addLogSink(sink: LogSink): () => void {
  sinks.add(sink);
  return () => {
    sinks.delete(sink);
  };
}

function write(level: LogLevel, message: string, error?: unknown): void {
  const entry: LogEntry = { level, message, error };
  for (const sink of sinks) {
    try {
      sink(entry);
    } catch {
      // Logging must never break the caller.
    }
  }
}

export const logger = {
  debug: (message: string, error?: unknown) => write("debug", message, error),
  info: (message: string, error?: unknown) => write("info", message, error),
  warn: (message: string, error?: unknown) => write("warn", message, error),
  error: (message: string, error?: unknown) => write("error", message, error),
};
