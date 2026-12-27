import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeftRight, Earth, History, Home, UserSearch } from "lucide-react";

import { UNRESOLVED_PAGE_SIZE, unresolvedArtistsQueryOptions } from "~/features/artist-resolution";
import { redirectsQueryOptions } from "~/features/redirects";
import { parseParams, rewindSummaryQueryOptions } from "~/features/rewind";
import { artistCountriesQueryOptions } from "~/features/world-map";

import SidebarItem from "./SidebarItem";
import SidebarSearch from "./SidebarSearch";
import SidebarSettings from "./SidebarSettings";

export default function Sidebar() {
  const iconSize = 18;
  const queryClient = useQueryClient();

  return (
    <nav
      aria-label="Main"
      className="
            z-50
            sticky
            top-0
            flex
            sm:flex-col
            justify-between
            sm:fixed
            sm:top-0
            sm:left-0
            sm:h-screen
            h-auto
            sm:w-auto
            w-full
            border-b
            sm:border-b-0
            sm:border-r
            border-border
            pt-2
            sm:py-10
            sm:px-3
            px-4
            bg-bg
            text-fg-secondary
        "
    >
      <div className="flex gap-4 sm:flex-col">
        <SidebarSearch size={iconSize} />
        <div className="hidden sm:flex"></div>
        <SidebarItem space={10} to="/" name="Home" onClick={() => {}} modal={<></>}>
          <Home size={iconSize} />
        </SidebarItem>
        <SidebarItem
          space={10}
          to="/world-map"
          name="World map"
          onClick={() => {}}
          modal={<></>}
          onIntent={() => void queryClient.prefetchQuery(artistCountriesQueryOptions(""))}
        >
          <Earth size={iconSize} />
        </SidebarItem>
        <SidebarItem
          space={10}
          to="/rewind"
          name="Rewind"
          onClick={() => {}}
          modal={<></>}
          onIntent={() => {
            const { year, month } = parseParams(new URLSearchParams());
            void queryClient.prefetchQuery(rewindSummaryQueryOptions(year, month));
          }}
        >
          <History size={iconSize} />
        </SidebarItem>
      </div>
      <div className="flex gap-4 sm:flex-col">
        <SidebarItem
          space={10}
          to="/redirects"
          name="Redirects"
          onClick={() => {}}
          modal={<></>}
          onIntent={() => void queryClient.prefetchQuery(redirectsQueryOptions)}
        >
          <ArrowLeftRight size={iconSize} />
        </SidebarItem>
        <SidebarItem
          space={10}
          to="/artists/unresolved"
          name="Unknown artists"
          onClick={() => {}}
          modal={<></>}
          onIntent={() =>
            void queryClient.prefetchQuery(
              unresolvedArtistsQueryOptions({ q: "", reason: "all", page: 1, limit: UNRESOLVED_PAGE_SIZE }),
            )
          }
        >
          <UserSearch size={iconSize} />
        </SidebarItem>
        <SidebarSettings size={iconSize} />
      </div>
    </nav>
  );
}
