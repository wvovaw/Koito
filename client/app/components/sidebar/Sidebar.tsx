import { ArrowLeftRight, Earth, History, Home } from "lucide-react";
import SidebarSearch from "./SidebarSearch";
import SidebarItem from "./SidebarItem";
import SidebarSettings from "./SidebarSettings";

export default function Sidebar() {
  const iconSize = 18;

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
            border-(--color-bg-tertiary)
            pt-2
            sm:py-10
            sm:px-3
            px-4
            bg-(--color-bg)
            text-(--color-fg-secondary)
        "
    >
      <div className="flex gap-4 sm:flex-col">
        <SidebarSearch size={iconSize} />
        <div className="hidden sm:flex"></div>
        <SidebarItem
          space={10}
          to="/"
          name="Home"
          onClick={() => {}}
          modal={<></>}
        >
          <Home size={iconSize} />
        </SidebarItem>
        <SidebarItem
          space={10}
          to="/world-map"
          name="World map"
          onClick={() => {}}
          modal={<></>}
        >
          <Earth size={iconSize} />
        </SidebarItem>
        <SidebarItem
          space={10}
          to="/rewind"
          name="Rewind"
          onClick={() => {}}
          modal={<></>}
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
        >
          <ArrowLeftRight size={iconSize} />
        </SidebarItem>
        <SidebarSettings size={iconSize} />
      </div>
    </nav>
  );
}
