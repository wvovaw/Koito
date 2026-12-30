import { useLocation, useNavigate } from "react-router";

import type { PrototypeScenario, PrototypeVariant } from "./prototypeData";

import { getScenarioInfo, parsePrototypeScenario, parsePrototypeVariant, PROTOTYPE_VARIANTS } from "./prototypeData";
import { PrototypeSwitcher } from "./PrototypeShared";
import { VariantA } from "./VariantA";
import { VariantB } from "./VariantB";
import { VariantC } from "./VariantC";

function PrototypeChrome({
  scenario,
  onScenarioChange,
}: {
  scenario: PrototypeScenario;
  onScenarioChange: (scenario: PrototypeScenario) => void;
}) {
  return (
    <div className="fixed left-1/2 top-1.5 z-[80] flex -translate-x-1/2 items-center gap-1 rounded-full border border-border bg-bg-secondary/95 px-2 py-1 text-[11px] shadow-lg backdrop-blur">
      <span className="hidden items-center rounded-full border border-warning/50 bg-warning/10 px-2 py-0.5 text-[9px] font-semibold uppercase tracking-wider text-warning sm:inline-flex">
        Prototype · item 17
      </span>
      <span className="hidden text-fg-tertiary md:inline">mock, без сохранения</span>
      <span className="hidden h-3.5 w-px bg-border md:block" />
      {(["artist", "album"] as const).map((key) => (
        <button
          key={key}
          type="button"
          aria-pressed={scenario === key}
          onClick={() => onScenarioChange(key)}
          className={`rounded-full px-2.5 py-0.5 text-[11px] font-medium transition-colors ${
            scenario === key ? "bg-fg text-bg" : "text-fg-secondary hover:text-fg"
          }`}
        >
          {getScenarioInfo(key).label}
        </button>
      ))}
    </div>
  );
}

function PrototypeWorkspace({ variant, scenario }: { variant: PrototypeVariant; scenario: PrototypeScenario }) {
  if (variant === "A") return <VariantA scenario={scenario} />;
  if (variant === "B") return <VariantB scenario={scenario} />;
  return <VariantC scenario={scenario} />;
}

export function DedupPreviewPrototypePage() {
  const location = useLocation();
  const navigate = useNavigate();
  const params = new URLSearchParams(location.search);
  const variant = parsePrototypeVariant(params.get("variant"));
  const scenario = parsePrototypeScenario(params.get("scenario"));
  const current = PROTOTYPE_VARIANTS.find((item) => item.key === variant) ?? PROTOTYPE_VARIANTS[0];

  const changeScenario = (next: PrototypeScenario) => {
    const nextParams = new URLSearchParams(location.search);
    nextParams.set("scenario", next);
    navigate(`${location.pathname}?${nextParams.toString()}`, { replace: true });
  };

  return (
    <main className="fixed inset-0 z-30 overflow-hidden bg-bg sm:left-[58px]">
      <PrototypeChrome scenario={scenario} onScenarioChange={changeScenario} />
      <PrototypeWorkspace key={`${variant}-${scenario}`} variant={variant} scenario={scenario} />
      <div className="sr-only" aria-live="polite">
        Вариант {current.key}: {current.name}. {current.description}
      </div>
      <PrototypeSwitcher variant={variant} />
    </main>
  );
}
