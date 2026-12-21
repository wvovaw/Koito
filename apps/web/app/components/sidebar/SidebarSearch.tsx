import { Search } from "lucide-react";
import { lazy, useCallback, useEffect, useState } from "react";

import { LazyBoundary } from "~/shared/ui/LazyBoundary";

import SidebarItem from "./SidebarItem";

const loadSearchModal = () => import("~/features/search");
const SearchModal = lazy(() => loadSearchModal().then((module) => ({ default: module.SearchModal })));

interface Props {
  size: number;
}

export default function SidebarSearch({ size }: Props) {
  const [open, setOpen] = useState(false);
  const [modalLoaded, setModalLoaded] = useState(false);

  const setModalOpen = useCallback((nextOpen: boolean) => {
    if (nextOpen) setModalLoaded(true);
    setOpen(nextOpen);
  }, []);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      const active = document.activeElement;
      const isTyping =
        active instanceof HTMLElement &&
        (active.tagName === "INPUT" || active.tagName === "TEXTAREA" || active.isContentEditable);

      if (!isTyping && e.key === "/") {
        e.preventDefault();
        setModalOpen(!open);
      }
    };

    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [open, setModalOpen]);

  return (
    <SidebarItem
      space={26}
      onClick={() => setModalOpen(true)}
      onIntent={() => void loadSearchModal()}
      name="Search"
      keyHint="/"
      modal={
        modalLoaded ? (
          <LazyBoundary fallback={null}>
            <SearchModal open={open} setOpen={setModalOpen} />
          </LazyBoundary>
        ) : null
      }
    >
      <Search size={size} />
    </SidebarItem>
  );
}
