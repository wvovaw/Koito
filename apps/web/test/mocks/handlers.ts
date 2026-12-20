import { http, HttpResponse } from "msw";

import { configFixture, firstActivityFixture, githubReleaseFixture, userFixture } from "./fixtures";

export const handlers = [
  http.get("*/apis/web/v1/user", () => HttpResponse.json(userFixture)),
  http.get("*/apis/web/v1/config", () => HttpResponse.json(configFixture)),
  http.get("*/apis/web/v1/first-activity", () => HttpResponse.json(firstActivityFixture)),
  http.get("https://api.github.com/repos/gabehf/koito/releases/latest", () => HttpResponse.json(githubReleaseFixture)),
];
