import { useEffect } from "react";
import { useLocation, useNavigate } from "react-router";

import type { DedupLevel, MockCoverStyle, TrackStatus } from "./prototypeData";

import { PROTOTYPE_VARIANTS, type PrototypeVariant } from "./prototypeData";
import { levelBorderClass, trackStatusClass, trackStatusLabel } from "./prototypeUtils";

function coverBackground(cover: MockCoverStyle): string {
  switch (cover.pattern) {
    case "rings":
      return `radial-gradient(circle at 72% 28%, transparent 0 16%, ${cover.accent}b0 16% 21%, transparent 21% 29%, ${cover.accent}70 29% 33%, transparent 33% 42%, ${cover.accent}50 42% 44%, transparent 44%), linear-gradient(135deg, ${cover.from}, ${cover.to})`;
    case "waves":
      return `repeating-radial-gradient(circle at 18% 82%, transparent 0 8px, ${cover.accent}45 8px 10px), linear-gradient(135deg, ${cover.from}, ${cover.to})`;
    case "bars":
      return `repeating-linear-gradient(90deg, transparent 0 9px, ${cover.accent}55 9px 14px), linear-gradient(135deg, ${cover.from}, ${cover.to})`;
    case "grid":
      return `repeating-linear-gradient(0deg, ${cover.accent}38 0 1px, transparent 1px 14px), repeating-linear-gradient(90deg, ${cover.accent}38 0 1px, transparent 1px 14px), linear-gradient(135deg, ${cover.from}, ${cover.to})`;
  }
}

interface MockCoverProps {
  cover: MockCoverStyle;
  alt: string;
  size?: number;
  className?: string;
}

export function MockCover({ cover, alt, size = 40, className = "" }: MockCoverProps) {
  return (
    <div
      role="img"
      aria-label={`Обложка: ${alt}`}
      className={`relative flex shrink-0 items-center justify-center overflow-hidden rounded-base border border-border ${className}`}
      style={{
        width: size,
        height: size,
        backgroundImage: coverBackground(cover),
        backgroundColor: cover.from,
      }}
    >
      <span
        aria-hidden="true"
        className="relative font-display font-bold leading-none tracking-tight"
        style={{
          color: cover.accent,
          textShadow: "0 1px 6px rgba(0, 0, 0, 0.45)",
          fontSize: `${Math.max(10, Math.round(size * 0.27))}px`,
        }}
      >
        {cover.mark}
      </span>
      <span
        aria-hidden="true"
        className="absolute inset-x-0 bottom-0 h-1/3 opacity-30"
        style={{ background: `linear-gradient(to top, ${cover.ink}, transparent)` }}
      />
    </div>
  );
}

interface LevelBadgeProps {
  level: DedupLevel;
  confidence: number;
  className?: string;
}

export function LevelBadge({ level, confidence, className = "" }: LevelBadgeProps) {
  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold leading-none ${levelBorderClass(level)} ${className}`}
      title={`Уровень ${level}, уверенность ${confidence}%`}
    >
      <span>{level}</span>
      <span className="opacity-80">{confidence}%</span>
    </span>
  );
}

export function TrackStatusBadge({ status }: { status: TrackStatus }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-full border px-1.5 py-0.5 text-[10px] font-medium leading-none ${trackStatusClass(status)}`}
    >
      {trackStatusLabel(status)}
    </span>
  );
}

export function MockTag({ className = "" }: { className?: string }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1 rounded-full border border-warning/50 bg-warning/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-warning ${className}`}
    >
      Prototype · mock
    </span>
  );
}

export function PrototypeSwitcher({ variant }: { variant: PrototypeVariant }) {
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
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
      const active = document.activeElement;
      const isTyping =
        active instanceof HTMLElement &&
        (active.tagName === "INPUT" ||
          active.tagName === "TEXTAREA" ||
          active.tagName === "SELECT" ||
          active.isContentEditable);
      if (isTyping) return;
      event.preventDefault();
      const index = PROTOTYPE_VARIANTS.findIndex((item) => item.key === variant);
      const delta = event.key === "ArrowLeft" ? -1 : 1;
      const next = PROTOTYPE_VARIANTS[(index + delta + PROTOTYPE_VARIANTS.length) % PROTOTYPE_VARIANTS.length];
      const params = new URLSearchParams(location.search);
      params.set("variant", next.key);
      navigate(`${location.pathname}?${params.toString()}`, { replace: true });
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [location.pathname, location.search, navigate, variant]);

  const current = PROTOTYPE_VARIANTS.find((item) => item.key === variant) ?? PROTOTYPE_VARIANTS[0];

  return (
    <div
      role="group"
      aria-label="Варианты прототипа"
      className="fixed bottom-4 left-1/2 z-[70] flex -translate-x-1/2 items-center gap-1.5 rounded-full border border-border bg-fg px-1.5 py-1.5 text-xs text-bg shadow-xl"
    >
      <button
        type="button"
        aria-label="Предыдущий вариант"
        onClick={() => cycle(-1)}
        className="grid h-7 w-7 place-items-center rounded-full bg-bg/10 text-sm hover:bg-bg/20"
      >
        ←
      </button>
      <span className="min-w-[220px] px-1 text-center font-medium">
        Прототип · {current.key} ({current.name})
      </span>
      <button
        type="button"
        aria-label="Следующий вариант"
        onClick={() => cycle(1)}
        className="grid h-7 w-7 place-items-center rounded-full bg-bg/10 text-sm hover:bg-bg/20"
      >
        →
      </button>
    </div>
  );
}
