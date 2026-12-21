import { Settings2 } from "lucide-react";
import { lazy, useCallback, useEffect, useState } from "react";

import { useAppContext } from "~/shared/providers/AppProvider";
import { LazyBoundary } from "~/shared/ui/LazyBoundary";

import SidebarItem from "./SidebarItem";

const loadSettingsModal = () => import("~/features/settings");
const SettingsModal = lazy(() => loadSettingsModal().then((module) => ({ default: module.SettingsModal })));

interface Props {
  size: number;
}

export default function SidebarSettings({ size }: Props) {
  const [open, setOpen] = useState(false);
  const [modalLoaded, setModalLoaded] = useState(false);
  const { updateAvailable } = useAppContext();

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

      if (!isTyping && e.key === "\\") {
        e.preventDefault();
        setModalOpen(!open);
      }
    };

    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [open, setModalOpen]);

  return (
    <SidebarItem
      space={30}
      onIntent={() => void loadSettingsModal()}
      keyHint="\"
      name="Settings"
      onClick={() => setModalOpen(true)}
      modal={
        modalLoaded ? (
          <LazyBoundary fallback={null}>
            <SettingsModal open={open} setOpen={setModalOpen} />
          </LazyBoundary>
        ) : null
      }
    >
      <Settings2 size={size} />
      {updateAvailable && <div className="h-1.5 w-1.5 rounded-full bg-info absolute top-1 right-1" />}
    </SidebarItem>
  );
}
