import { useState } from "react";

import AllTimeStats from "~/components/AllTimeStats";
import { TopAlbumsCard, TopArtistsCard, TopTracks } from "~/features/charts";
import { ActivityGrid, LastPlayed } from "~/features/listens";
import { pageMeta } from "~/shared/lib/meta";

import type { Route } from "./+types/Home";

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Koito", "Koito", error);

export default function Home(_props: Route.ComponentProps) {
  const [artistsPeriod, setArtistsPeriod] = useState("week");
  const [albumsPeriod, setAlbumsPeriod] = useState("week");
  const [tracksPeriod, setTracksPeriod] = useState("week");

  return (
    <main className="flex grow flex-col pb-4 w-full">
      <h1 className="sr-only">Home</h1>
      <div className="flex flex-col gap-10 md:gap-12 min-h-0 mt-8 sm:mt-10 mx-4 sm:mx-10">
        <div className="flex flex-col gap-8 lg:flex-row lg:items-start lg:justify-between">
          <AllTimeStats />
          <ActivityGrid />
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-x-10 gap-y-12 items-start">
          <TopArtistsCard period={artistsPeriod} onPeriodChange={setArtistsPeriod} />
          <TopAlbumsCard period={albumsPeriod} onPeriodChange={setAlbumsPeriod} />
          <TopTracks period={tracksPeriod} onPeriodChange={setTracksPeriod} limit={10} className="min-w-0 w-full" />
          <div className="md:col-span-2 xl:col-span-3 min-w-0">
            <LastPlayed showNowPlaying={true} limit={28} showSeeMore />
          </div>
        </div>
      </div>
    </main>
  );
}
