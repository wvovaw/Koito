import type { TrackRedirect } from "~/shared/api/client";

export type RedirectFilter = "all" | "active" | "paused";

export function filterRedirects(redirects: TrackRedirect[], filter: RedirectFilter): TrackRedirect[] {
  if (filter === "active") {
    return redirects.filter((redirect) => redirect.enabled);
  }
  if (filter === "paused") {
    return redirects.filter((redirect) => !redirect.enabled);
  }
  return redirects;
}
