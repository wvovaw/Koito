import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { themes } from "~/shared/styles/themes.css";

import { statsFixture } from "../mocks/fixtures";
import { renderApp } from "../render";

describe("Home smoke", () => {
  it("boots the app shell and renders Home data from MSW", async () => {
    renderApp();

    expect(await screen.findByRole("heading", { level: 1, name: "Home" })).toBeInTheDocument();

    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(within(nav).getByRole("link", { name: "Home" })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: "World map" })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: "Rewind" })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: "Redirects" })).toBeInTheDocument();
    expect(within(nav).getByRole("button", { name: "Search" })).toBeInTheDocument();
    expect(within(nav).getByRole("button", { name: "Settings" })).toBeInTheDocument();
    expect(screen.getByRole("contentinfo")).toBeInTheDocument();

    await waitFor(() => expect(document.documentElement).toHaveAttribute("data-theme", "yuu"));
    expect(localStorage.getItem("bgcolor")).toBe(themes.yuu.bg);

    await screen.findByText(String(statsFixture.minutes_listened));
    const statsCard = screen.getByRole("heading", { name: /all time stats/i }).parentElement!;
    expect(within(statsCard).getByText(String(statsFixture.minutes_listened))).toBeInTheDocument();
    expect(within(statsCard).getByText(String(statsFixture.listen_count))).toBeInTheDocument();
    expect(within(statsCard).getByText(String(statsFixture.track_count))).toBeInTheDocument();
    expect(within(statsCard).getByText(String(statsFixture.album_count))).toBeInTheDocument();
    expect(within(statsCard).getByText(String(statsFixture.artist_count))).toBeInTheDocument();
    expect(within(statsCard).getByText(String(statsFixture.days_active))).toBeInTheDocument();
    expect(within(statsCard).getByText(String(statsFixture.longest_streak))).toBeInTheDocument();
    expect(within(statsCard).getByText(statsFixture.avg_daily_plays.toFixed(1))).toBeInTheDocument();
    expect(within(statsCard).getByText(statsFixture.tracks_per_artist.toFixed(1))).toBeInTheDocument();
    expect(within(statsCard).getByText(statsFixture.albums_per_artist.toFixed(1))).toBeInTheDocument();

    expect(
      await screen.findByRole("group", { name: /listening activity over the last \d+ weeks/i }),
    ).toBeInTheDocument();
    expect(screen.getByText(/Streak ·/)).toHaveTextContent("Streak · 17");

    await screen.findByText("Fixture Artist Alpha");
    expect(screen.getByRole("heading", { name: /top artists/i })).toBeInTheDocument();
    expect(screen.getByText("Fixture Artist Beta")).toBeInTheDocument();

    await screen.findByText("Fixture Album Alpha");
    expect(screen.getByRole("heading", { name: /top albums/i })).toBeInTheDocument();
    expect(screen.getByText("Fixture Album Beta")).toBeInTheDocument();

    await screen.findByText("Fixture Track Alpha");
    expect(screen.getByRole("heading", { name: /top tracks/i })).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Beta")).toBeInTheDocument();

    await screen.findByText("Fixture Listen One");
    await screen.findByText("Fixture Now Playing Track");
    expect(screen.getByRole("heading", { name: /last played/i })).toBeInTheDocument();
    expect(screen.getByText("Fixture Listen Two")).toBeInTheDocument();
    expect(screen.getByText("Now Playing")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /see more/i })).toBeInTheDocument();
  });
});
