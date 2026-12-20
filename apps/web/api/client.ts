const FALLBACK_ORIGIN = "http://localhost:3000";

export type QueryParams = Record<string, string | number | undefined>;

export class HttpError extends Error {
  readonly status: number;
  readonly body: unknown;

  constructor(message: string, status: number, body?: unknown) {
    super(message);
    this.name = "HttpError";
    this.status = status;
    this.body = body;
  }
}

export function getApiBaseUrl(): string {
  const configured = import.meta.env.VITE_API_BASE_URL;
  if (configured) {
    return configured;
  }
  if (typeof window !== "undefined" && window.location?.origin) {
    return window.location.origin;
  }
  return FALLBACK_ORIGIN;
}

export function resolveApiUrl(path: string, baseUrl?: string): string {
  if (/^https?:\/\//i.test(path)) {
    return path;
  }

  const base = (baseUrl ?? getApiBaseUrl()).replace(/\/+$/, "");
  const normalizedPath = path.replace(/^\/+/, "");
  const [pathname, ...rest] = normalizedPath.split(/(?=[?#])/);
  const cleanPath = pathname.replace(/\/{2,}/g, "/");
  return `${base}/${cleanPath}${rest.join("")}`;
}

export function appendQueryParams(path: string, params?: QueryParams): string {
  if (!params) {
    return path;
  }

  const hashIndex = path.indexOf("#");
  const hash = hashIndex >= 0 ? path.slice(hashIndex) : "";
  const withoutHash = hashIndex >= 0 ? path.slice(0, hashIndex) : path;
  const queryIndex = withoutHash.indexOf("?");
  const pathname = queryIndex >= 0 ? withoutHash.slice(0, queryIndex) : withoutHash;
  const searchParams = new URLSearchParams(queryIndex >= 0 ? withoutHash.slice(queryIndex + 1) : "");

  let changed = false;
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined) {
      searchParams.set(key, String(value));
      changed = true;
    }
  }

  if (!changed) {
    return path;
  }

  const query = searchParams.toString();
  return `${pathname}${query ? `?${query}` : ""}${hash}`;
}

export function apiRequest(path: string, init?: RequestInit): Promise<Response> {
  return fetch(resolveApiUrl(path), init);
}

interface ParsedBody {
  data: unknown;
  raw: string;
  isJson: boolean;
}

async function readResponseBody(response: Response): Promise<ParsedBody> {
  if (response.status === 204) {
    return { data: undefined, raw: "", isJson: false };
  }

  const raw = await response.text();
  if (!raw) {
    return { data: undefined, raw: "", isJson: false };
  }

  try {
    return { data: JSON.parse(raw), raw, isJson: true };
  } catch {
    return { data: undefined, raw, isJson: false };
  }
}

export async function parseJsonResponse<T>(response: Response): Promise<T> {
  const body = await readResponseBody(response);

  if (!response.ok) {
    const parsed = body.data;
    const parsedError =
      parsed &&
      typeof parsed === "object" &&
      "error" in parsed &&
      typeof parsed.error === "string" &&
      parsed.error.length > 0
        ? parsed.error
        : undefined;
    const message = parsedError ?? (body.raw.trim() || `HTTP ${response.status} ${response.statusText}`.trim());
    throw new HttpError(message, response.status, parsed ?? (body.raw || undefined));
  }

  if (response.status === 204 || !body.raw) {
    return undefined as T;
  }
  if (!body.isJson) {
    throw new Error(`Invalid JSON response (HTTP ${response.status})`);
  }
  return body.data as T;
}

export async function apiFetch<T>(path: string, params?: QueryParams, init?: RequestInit): Promise<T> {
  const response = await apiRequest(appendQueryParams(path, params), init);
  return parseJsonResponse<T>(response);
}
