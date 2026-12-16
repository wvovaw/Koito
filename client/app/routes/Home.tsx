import type { Route } from "./+types/Home";
import TopTracks from "~/components/TopTracks";
import LastPlayed from "~/components/LastPlayed";
import ActivityGrid from "~/components/ActivityGrid";
import TopArtistsCard from "~/components/TopArtistsCard";
import AllTimeStats from "~/components/AllTimeStats";
import { useAppContext } from "~/providers/AppProvider";
import TopAlbumsCard from "~/components/TopAlbumsCard";
import PinnedItemGrid from "~/components/PinnedItemGrid";
import { useState } from "react";

export function meta({}: Route.MetaArgs) {
  return [{ title: "Koito" }, { name: "description", content: "Koito" }];
}

export default function Home() {
  const [artistsPeriod, setArtistsPeriod] = useState("week");
  const [albumsPeriod, setAlbumsPeriod] = useState("week");
  const [tracksPeriod, setTracksPeriod] = useState("week");

  const { homeItems } = useAppContext();

  return (
    <main className="flex grow flex-col pb-4 w-full">
      <h1 className="sr-only">Home</h1>
      <div className="flex flex-col gap-10 md:gap-12 min-h-0 mt-8 sm:mt-10 mx-4 sm:mx-10">
        <div className="flex flex-col gap-8 lg:flex-row lg:items-start lg:justify-between">
          <AllTimeStats />
          <ActivityGrid configurable />
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-x-10 gap-y-12 items-start">
          {/*<PinnedItemGrid />*/}
          <TopArtistsCard
            period={artistsPeriod}
            onPeriodChange={setArtistsPeriod}
          />
          <TopAlbumsCard
            period={albumsPeriod}
            onPeriodChange={setAlbumsPeriod}
          />
          <TopTracks
            period={tracksPeriod}
            onPeriodChange={setTracksPeriod}
            limit={10}
            className="min-w-0 w-full"
          />
          <div className="md:col-span-2 xl:col-span-3 min-w-0">
            <LastPlayed showNowPlaying={true} limit={28} showSeeMore />
          </div>
        </div>
      </div>
    </main>
  );
}
