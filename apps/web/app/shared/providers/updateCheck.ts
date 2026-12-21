import semver from "semver";

import { fetchExternalJson } from "~/shared/api/client";

export const LATEST_RELEASE_URL = "https://api.github.com/repos/wvovaw/Koito/releases/latest";

export interface GitHubRelease {
  tag_name?: string;
  html_url: string;
  name: string;
  body: string;
}

export function isNewerVersion(current: string, latest: string): boolean {
  if (!semver.valid(current) || !semver.valid(latest)) {
    return false;
  }
  return semver.gt(latest, current);
}

export function getLatestRelease(): Promise<GitHubRelease> {
  return fetchExternalJson<GitHubRelease>(LATEST_RELEASE_URL);
}

export async function checkForUpdate(current: string): Promise<boolean> {
  const release = await getLatestRelease();
  if (!release?.tag_name) {
    return false;
  }
  return isNewerVersion(current, release.tag_name);
}
