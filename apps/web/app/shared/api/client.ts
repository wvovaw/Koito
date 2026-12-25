import type { Client, ClientOptions, Middleware } from "openapi-fetch";

import createOpenApiClient from "openapi-fetch";

import type { components, operations, paths } from "./generated/schema";

export type { components, operations, paths };

const FALLBACK_ORIGIN = "http://localhost:3000";

export type ApiClient = Client<paths>;

export type ApiFetch = (request: Request) => Promise<Response>;

export interface ApiClientOptions extends Omit<ClientOptions, "baseUrl" | "fetch"> {
  baseUrl?: string;
  fetch?: ApiFetch;
}

export interface ApiErrorOptions {
  status: number;
  body?: unknown;
  cause?: unknown;
  aborted?: boolean;
}

export class ApiError extends Error {
  readonly status: number;
  readonly body: unknown;
  readonly aborted: boolean;

  constructor(message: string, options: ApiErrorOptions) {
    super(message, options.cause === undefined ? undefined : { cause: options.cause });
    this.name = "ApiError";
    this.status = options.status;
    this.body = options.body;
    this.aborted = options.aborted ?? false;
  }
}

export interface ApiResult<T> {
  data?: T;
  error?: unknown;
  response: Response;
}

export type ApiErrorListener = (error: ApiError) => void;

const apiErrorListeners = new Set<ApiErrorListener>();

export function subscribeApiErrors(listener: ApiErrorListener): () => void {
  apiErrorListeners.add(listener);
  return () => {
    apiErrorListeners.delete(listener);
  };
}

function notifyApiError(error: ApiError): void {
  if (error.status !== 401 && error.status !== 403) {
    return;
  }
  for (const listener of apiErrorListeners) {
    try {
      listener(error);
    } catch {}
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

function serializeBody(body: unknown): BodyInit {
  if (body instanceof FormData || body instanceof URLSearchParams || body instanceof Blob || typeof body === "string") {
    return body;
  }
  return JSON.stringify(body);
}

function isAbortError(error: unknown): boolean {
  return typeof error === "object" && error !== null && "name" in error && error.name === "AbortError";
}

function networkError(cause: unknown, aborted: boolean): ApiError {
  if (aborted) {
    return new ApiError("Request aborted", { status: 0, cause, aborted: true });
  }
  const detail = cause instanceof Error && cause.message ? cause.message : String(cause ?? "");
  return new ApiError(detail ? `Network error: ${detail}` : "Network error", { status: 0, cause });
}

function normalizeFetch(baseFetch: ApiFetch): ApiFetch {
  return async (request) => {
    if (request.signal.aborted) {
      throw networkError(request.signal.reason, true);
    }
    try {
      return await baseFetch(request);
    } catch (cause) {
      if (cause instanceof ApiError) {
        throw cause;
      }
      throw networkError(cause, request.signal.aborted || isAbortError(cause));
    }
  };
}

const isJsonContentType = (contentType: string | null) => contentType !== null && /json/i.test(contentType);

const nonJsonSuccessGuard: Middleware = {
  async onResponse({ response, options }) {
    if (!response.ok || options.parseAs !== "json" || response.status === 204 || response.status === 205) {
      return;
    }
    if (isJsonContentType(response.headers.get("content-type"))) {
      return;
    }
    const raw = await response.clone().text();
    if (!raw.trim()) {
      return;
    }
    try {
      JSON.parse(raw);
    } catch (cause) {
      throw new ApiError(`Unexpected non-JSON response (HTTP ${response.status})`, {
        status: response.status,
        body: raw,
        cause,
      });
    }
  },
};

export function createClient(options: ApiClientOptions = {}): ApiClient {
  const { baseUrl, fetch, bodySerializer, ...rest } = options;
  const fetchImpl: ApiFetch = fetch ?? ((request) => globalThis.fetch(request));
  const client = createOpenApiClient<paths>({
    ...rest,
    baseUrl: baseUrl?.trim() || getApiBaseUrl(),
    fetch: normalizeFetch(fetchImpl),
    bodySerializer: bodySerializer ?? serializeBody,
  });
  client.use(nonJsonSuccessGuard);
  return client;
}

function extractErrorMessage(body: unknown): string | undefined {
  if (typeof body === "string") {
    const text = body.trim();
    if (text) {
      try {
        const parsed: unknown = JSON.parse(text);
        const nested = extractErrorMessage(parsed);
        if (nested) {
          return nested;
        }
      } catch {}
      return text;
    }
  }
  if (body !== null && typeof body === "object" && "error" in body) {
    const message = body.error;
    if (typeof message === "string" && message.trim()) {
      return message.trim();
    }
  }
  return undefined;
}

export function toApiError(body: unknown, response: Response): ApiError {
  const normalizedBody = body === "" || body === undefined ? undefined : body;
  const message = extractErrorMessage(body) ?? `HTTP ${response.status} ${response.statusText}`.trim();
  return new ApiError(message, { status: response.status, body: normalizedBody });
}

export async function unwrap<T>(result: ApiResult<T>): Promise<T> {
  if (!result.response.ok || result.error !== undefined) {
    const error = toApiError(result.error, result.response);
    notifyApiError(error);
    throw error;
  }
  return result.data as T;
}

export async function fetchExternalJson<T>(url: string, init?: RequestInit): Promise<T> {
  const request = new Request(url, init);
  const response = await normalizeFetch((req) => globalThis.fetch(req))(request);
  const raw = response.status === 204 ? "" : await response.text();
  let body: unknown;
  if (raw) {
    try {
      body = JSON.parse(raw);
    } catch (cause) {
      if (response.ok) {
        throw new ApiError(`Unexpected non-JSON response (HTTP ${response.status})`, {
          status: response.status,
          body: raw,
          cause,
        });
      }
      body = raw;
    }
  }
  if (!response.ok) {
    throw toApiError(body, response);
  }
  return body as T;
}

export type Schema = components["schemas"];
export type Period = components["parameters"]["Period"];

const PERIODS = ["day", "week", "month", "year", "all_time"] as const satisfies readonly Period[];

export function isPeriod(value: string | null | undefined): value is Period {
  return PERIODS.some((period) => period === value);
}

export type ErrorResponse = Schema["Error"];
export type ImageList = Schema["ImageList"];
export type User = Schema["User"];
export type ApiKey = Schema["ApiKey"];
export type CreatedApiKey = Schema["CreatedApiKey"];
export type Config = Schema["ConfigResponse"];
export type LoginRequest = Schema["LoginRequest"];
export type UpdateUserRequest = Schema["UpdateUserRequest"];
export type GenerateApiKeyRequest = Schema["GenerateApiKeyRequest"];
export type UpdateApiKeyRequest = Schema["UpdateApiKeyRequest"];
export type SimpleArtist = Schema["SimpleArtist"];
export type SimpleTrack = Schema["SimpleTrack"];
export type Alias = Schema["Alias"];
export type Artist = Schema["Artist"];
export type Album = Schema["Album"];
export type Track = Schema["Track"];
export type Listen = Schema["Listen"];
export type TrackRedirect = Schema["TrackRedirect"];
export type RankedArtist = Schema["RankedArtist"];
export type RankedAlbum = Schema["RankedAlbum"];
export type RankedTrack = Schema["RankedTrack"];
export type PaginatedArtistsResponse = Schema["PaginatedArtistsResponse"];
export type ArtistResolutionCandidate = Schema["ArtistResolutionCandidate"];
export type ArtistResolutionCandidatesResponse = Schema["ArtistResolutionCandidatesResponse"];
export type PaginatedAlbumsResponse = Schema["PaginatedAlbumsResponse"];
export type PaginatedTracksResponse = Schema["PaginatedTracksResponse"];
export type PaginatedListensResponse = Schema["PaginatedListensResponse"];
export type ArtistCountryCount = Schema["ArtistCountryCount"];
export type ArtistCountriesResponse = Schema["ArtistCountriesResponse"];
export type InterestBucket = Schema["InterestBucket"];
export type ListenActivityItem = Schema["ListenActivityItem"];
export type ListenActivityResponse = Schema["ListenActivityResponse"];
export type FirstActivityResponse = Schema["FirstActivityResponse"];
export type NowPlayingNotPlaying = Schema["NowPlayingNotPlaying"];
export type NowPlayingPlaying = Schema["NowPlayingPlaying"];
export type NowPlaying = Schema["NowPlaying"];
export type Stats = Schema["StatsResponse"];
export type SearchResponse = Schema["SearchResponse"];
export type Summary = Schema["Summary"];
export type RewindStats = Summary;
export type AliasRequest = Schema["AliasRequest"];
export type MergeArtistRequest = Schema["MergeArtistRequest"];
export type MergeAlbumRequest = Schema["MergeAlbumRequest"];
export type MergeTrackRequest = Schema["MergeTrackRequest"];
export type UpdateArtistRequest = Schema["UpdateArtistRequest"];
export type UpdateAlbumRequest = Schema["UpdateAlbumRequest"];
export type UpdateTrackRequest = Schema["UpdateTrackRequest"];
export type SetPrimaryArtistRequest = Schema["SetPrimaryArtistRequest"];
export type AddTrackArtistsRequest = Schema["AddTrackArtistsRequest"];
export type SubmitListenRequest = Schema["SubmitListenRequest"];
export type UpdateTrackRedirectRequest = Schema["UpdateTrackRedirectRequest"];
export type ImageUploadRequest = Schema["ImageUploadRequest"];
export type ImageUploadResponse = Schema["ImageUploadResponse"];
export type TrackMergeConflictResponse = Schema["TrackMergeConflictResponse"];
export type KoitoExport = Schema["KoitoExport"];
export type KoitoExportListen = Schema["KoitoExportListen"];
export type KoitoExportTrack = Schema["KoitoExportTrack"];
export type KoitoExportAlbum = Schema["KoitoExportAlbum"];
export type KoitoExportArtist = Schema["KoitoExportArtist"];
export type LbzSubmitListenRequest = Schema["LbzSubmitListenRequest"];
export type LbzSubmitListenPayload = Schema["LbzSubmitListenPayload"];
export type LbzTrackMeta = Schema["LbzTrackMeta"];
export type LbzMBIDMapping = Schema["LbzMBIDMapping"];
export type LbzArtist = Schema["LbzArtist"];
export type LbzAdditionalInfo = Schema["LbzAdditionalInfo"];
export type LbzStatusResponse = Schema["LbzStatusResponse"];
export type LbzValidateResponse = Schema["LbzValidateResponse"];

export const apiClient = createClient();
