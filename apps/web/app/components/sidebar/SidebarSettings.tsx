import { Settings2 } from "lucide-react";
import { useEffect, useState } from "react";

import { SettingsModal } from "~/features/settings";
import { useAppContext } from "~/shared/providers/AppProvider";

import SidebarItem from "./SidebarItem";

interface Props {
  size: number;
}

export default function SidebarSettings({ size }: Props) {
  const [open, setOpen] = useState(false);
  const { updateAvailable } = useAppContext();

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      const active = document.activeElement;
      const isTyping =
        active instanceof HTMLElement &&
        (active.tagName === "INPUT" || active.tagName === "TEXTAREA" || active.isContentEditable);

      if (!isTyping && e.key === "\\") {
        e.preventDefault();
        setOpen(!open);
      }
    };

    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [open]);

  return (
    <SidebarItem
      space={30}
      keyHint="\"
      name="Settings"
      onClick={() => setOpen(true)}
      modal={<SettingsModal open={open} setOpen={setOpen} />}
    >
      <Settings2 size={size} />
      {updateAvailable && <div className="h-1.5 w-1.5 rounded-full bg-info absolute top-1 right-1" />}
    </SidebarItem>
  );
}
