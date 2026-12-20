import type { Config, User } from "api/api";

export const userFixture: User = {
  id: 1,
  username: "admin",
  role: "admin",
};

export const configFixture: Config = {
  default_theme: "yuu",
};

export const firstActivityFixture = {
  time: "2024-01-01T00:00:00Z",
};

export const githubReleaseFixture = {
  tag_name: "0.0.0",
};
