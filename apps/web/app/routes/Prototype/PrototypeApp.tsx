import { ArrowLeftRight } from "lucide-react";
import { useState } from "react";
import { useLocation, useNavigate } from "react-router";

import type { PrototypeScenario, PrototypeVariant } from "./prototypeData";

import { getScenarioInfo, parsePrototypeScenario, parsePrototypeVariant, PROTOTYPE_VARIANTS } from "./prototypeData";
import { MockCover, MockTag, PrototypeSwitcher } from "./PrototypeShared";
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
    <div className="fixed left-1/2 top-2 z-[80] flex -translate-x-1/2 items-center gap-1 rounded-full border border-border bg-bg-secondary/95 px-2 py-1.5 text-[11px] shadow-lg backdrop-blur">
      <span className="hidden items-center rounded-full border border-warning/50 bg-warning/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-warning sm:inline-flex">
        Prototype · item 17
      </span>
      <span className="hidden text-fg-tertiary md:inline">mock, без сохранения</span>
      <span className="hidden h-4 w-px bg-border md:block" />
      {(["artist", "album"] as const).map((key) => (
        <button
          key={key}
          type="button"
          aria-pressed={scenario === key}
          onClick={() => onScenarioChange(key)}
          className={`rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors ${
            scenario === key ? "bg-fg text-bg" : "text-fg-secondary hover:text-fg"
          }`}
        >
          {getScenarioInfo(key).label}
        </button>
      ))}
    </div>
  );
}

function MockBackdrop({
  scenario,
  opened,
  onOpen,
}: {
  scenario: PrototypeScenario;
  opened: boolean;
  onOpen: () => void;
}) {
  const info = getScenarioInfo(scenario);
  return (
    <div aria-hidden={opened ? true : undefined} className="mx-auto w-full max-w-[1180px] px-4 pb-28 pt-20 sm:px-8">
      <div className="flex flex-col gap-6 md:flex-row md:items-start">
        <MockCover cover={info.cover} alt={info.backTitle} size={232} className="shadow-2xl" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[11px] font-semibold uppercase tracking-[0.18em] text-fg-tertiary">
              {info.shortLabel}
            </span>
            <MockTag />
          </div>
          <h1 className="mt-2 font-display text-4xl font-semibold leading-tight sm:text-5xl">{info.backTitle}</h1>
          <p className="mt-2 text-sm text-fg-secondary">{info.backSubtitle}</p>
          <p className="mt-1 text-sm text-fg-secondary">{info.backMeta}</p>
          <div className="mt-5 flex flex-wrap items-center gap-3">
            <button
              type="button"
              onClick={onOpen}
              className="inline-flex items-center gap-2 rounded-base bg-primary px-4 py-2.5 text-sm font-medium text-bg transition-colors hover:bg-primary-dim"
            >
              <ArrowLeftRight size={16} />
              {info.actionLabel}
            </button>
            <span className="text-xs text-fg-tertiary">
              {opened ? "Предпросмотр открыт" : "Нажмите, чтобы снова открыть предпросмотр"}
            </span>
          </div>
          <p className="mt-4 max-w-2xl rounded-base border border-warning/35 bg-warning/10 px-3 py-2 text-xs leading-relaxed text-fg-secondary">
            <strong className="font-semibold text-warning">Prototype · mock.</strong> {info.note}
          </p>
        </div>
      </div>

      <div className="mt-10 grid gap-4 sm:grid-cols-3">
        {[
          {
            label: "Дубли релизов",
            value: scenario === "artist" ? "6 кандидатов" : "1 пара",
            note: "A/B — с галочкой, C/D — вручную",
          },
          {
            label: "Сводка",
            value: scenario === "artist" ? "4 релиза к удалению" : "выбор вручную",
            note: "пересчитывается по галочкам",
          },
          { label: "Данные", value: "Mock only", note: "backend, OpenAPI и API не используются" },
        ].map((card) => (
          <div key={card.label} className="card p-4">
            <p className="text-[10px] font-semibold uppercase tracking-wider text-fg-tertiary">{card.label}</p>
            <p className="mt-1 font-display text-lg font-semibold">{card.value}</p>
            <p className="mt-0.5 text-xs text-fg-secondary">{card.note}</p>
          </div>
        ))}
      </div>
    </div>
  );
}

function PrototypeWorkspace({ variant, scenario }: { variant: PrototypeVariant; scenario: PrototypeScenario }) {
  const [closed, setClosed] = useState(false);

  return (
    <>
      <MockBackdrop scenario={scenario} opened={!closed} onOpen={() => setClosed(false)} />
      {!closed && variant === "A" && <VariantA scenario={scenario} onClose={() => setClosed(true)} />}
      {!closed && variant === "B" && <VariantB scenario={scenario} onClose={() => setClosed(true)} />}
      {!closed && variant === "C" && <VariantC scenario={scenario} onClose={() => setClosed(true)} />}
    </>
  );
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
    <main className="relative min-h-screen w-full">
      <PrototypeChrome scenario={scenario} onScenarioChange={changeScenario} />
      <PrototypeWorkspace key={`${variant}-${scenario}`} variant={variant} scenario={scenario} />
      <div className="sr-only" aria-live="polite">
        Вариант {current.key}: {current.name}. {current.description}
      </div>
      <PrototypeSwitcher variant={variant} />
    </main>
  );
}
