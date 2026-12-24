import { useEffect } from "react";
import { useLocation, useNavigate } from "react-router";

import { PROTOTYPE_VARIANTS, type PrototypeVariant } from "./prototypeData";

interface Props {
  variant: PrototypeVariant;
}

export function PrototypeSwitcher({ variant }: Props) {
  const location = useLocation();
  const navigate = useNavigate();

  const setVariant = (next: PrototypeVariant) => {
    const params = new URLSearchParams(location.search);
    params.set("variant", next);
    navigate(`${location.pathname}?${params.toString()}`, { replace: true });
  };

  const cycle = (delta: number) => {
    const index = PROTOTYPE_VARIANTS.findIndex((item) => item.key === variant);
    const next = PROTOTYPE_VARIANTS[(index + delta + PROTOTYPE_VARIANTS.length) % PROTOTYPE_VARIANTS.length];
    setVariant(next.key);
  };

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      const active = document.activeElement;
      const isTyping =
        active instanceof HTMLElement &&
        (active.tagName === "INPUT" || active.tagName === "TEXTAREA" || active.isContentEditable);
      if (isTyping) return;
      if (event.key === "ArrowLeft") {
        event.preventDefault();
        cycle(-1);
      }
      if (event.key === "ArrowRight") {
        event.preventDefault();
        cycle(1);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  });

  const current = PROTOTYPE_VARIANTS.find((item) => item.key === variant) ?? PROTOTYPE_VARIANTS[0];

  return (
    <div
      role="group"
      aria-label="Prototype variants"
      className="fixed bottom-4 left-1/2 z-[70] flex -translate-x-1/2 items-center gap-1.5 rounded-full border border-border bg-fg px-1.5 py-1.5 text-xs text-bg shadow-lg"
    >
      <button
        type="button"
        aria-label="Previous variant"
        onClick={() => cycle(-1)}
        className="grid h-7 w-7 place-items-center rounded-full bg-bg/10 text-sm hover:bg-bg/20"
      >
        ←
      </button>
      <span className="min-w-[190px] px-1 text-center font-medium">
        Prototype · {current.key} ({current.name})
      </span>
      <button
        type="button"
        aria-label="Next variant"
        onClick={() => cycle(1)}
        className="grid h-7 w-7 place-items-center rounded-full bg-bg/10 text-sm hover:bg-bg/20"
      >
        →
      </button>
    </div>
  );
}
