import { ArrowRight, Check, Lock, Merge } from "lucide-react";
import { useState } from "react";

import type { DedupCandidate, DedupLevel, MockRelease, PrototypeScenario } from "./prototypeData";

import { getScenarioCandidates, getScenarioInfo } from "./prototypeData";
import { MockCover, MockTag, SwitchVisual, ToggleSwitch, WarningChips, ZoneMark } from "./PrototypeShared";
import {
  catalogAfterTotals,
  catalogTotals,
  defaultSelectedIds,
  droppedDuplicatesOf,
  finalListensOf,
  isBlockedCandidate,
  pluralCount,
  removedReleaseCount,
  removedReleasesOf,
  selectedResults,
  summarize,
  survivorOf,
  transferredListensOf,
  ZONE_META,
  ZONE_ORDER,
  zoneCandidates,
  zoneEligibleCandidates,
} from "./prototypeUtils";

function ReleaseNode({
  release,
  target,
  selected,
  tone,
  finalListens,
  roomy = false,
}: {
  release: MockRelease;
  target?: boolean;
  selected: boolean;
  tone: string;
  finalListens?: number;
  roomy?: boolean;
}) {
  const listens = target && selected && finalListens !== undefined ? finalListens : release.listens;

  return (
    <span
      className={`inline-flex items-center rounded-base border ${roomy ? "gap-2 px-2 py-1.5" : "gap-1.5 px-1.5 py-1"} ${
        target
          ? selected
            ? `border-current bg-bg ${tone}`
            : "border-success/45 bg-bg text-fg"
          : selected
            ? "border-dashed border-border bg-bg/45 text-fg-secondary opacity-70"
            : "border-border bg-bg-secondary/80 text-fg-secondary"
      }`}
    >
      <MockCover cover={release.cover} alt={release.title} size={roomy ? 28 : 20} />
      <span className="flex flex-col leading-none">
        <span className={`font-mono font-semibold ${roomy ? "text-[12px]" : "text-[10px]"} ${target ? "" : "text-fg"}`}>
          #{release.id}
        </span>
        <span
          className={`mt-0.5 whitespace-nowrap leading-none text-fg-tertiary ${roomy ? "text-[10px]" : "text-[8px]"}`}
        >
          {release.trackCount}т · {listens}♫
        </span>
      </span>
      {target && (
        <span
          className={`ml-0.5 rounded-full border border-current/35 font-semibold uppercase leading-none ${
            roomy ? "px-1.5 py-1 text-[9px]" : "px-1 py-0.5 text-[8px]"
          }`}
        >
          цель
        </span>
      )}
    </span>
  );
}

function CandidateNode({
  candidate,
  selected,
  level,
  onToggle,
  roomy = false,
}: {
  candidate: DedupCandidate;
  selected: boolean;
  level: DedupLevel;
  onToggle: () => void;
  roomy?: boolean;
}) {
  const meta = ZONE_META[level];
  const survivor = survivorOf(candidate);
  const sources = removedReleasesOf(candidate);
  const blocked = isBlockedCandidate(candidate);

  return (
    <button
      type="button"
      role="switch"
      aria-checked={selected}
      aria-label={`Слить: ${candidate.title}`}
      title={candidate.reason}
      onClick={onToggle}
      className={`group relative flex flex-col rounded-base border text-left transition-all ${
        roomy ? "min-h-[188px] p-3.5" : "min-h-0 flex-1 p-2.5"
      } ${
        selected
          ? `${meta.activeBorder} ${meta.activeBg}`
          : blocked
            ? "border-warning/35 bg-bg/50 hover:border-warning/60"
            : "border-border bg-bg/55 hover:border-fg-tertiary/60"
      }`}
    >
      <span className="flex shrink-0 items-center gap-2">
        <span className={`truncate text-xs font-semibold ${selected ? "text-fg" : "text-fg-secondary"}`}>
          {candidate.shortTitle}
        </span>
        {blocked && <Lock size={11} className="shrink-0 text-warning" />}
        <span className="ml-auto flex shrink-0 items-center gap-1.5">
          <span className={`text-[9px] uppercase tracking-wide ${selected ? meta.text : "text-fg-tertiary"}`}>
            {selected ? "в плане" : blocked ? "проверить" : "выкл"}
          </span>
          <SwitchVisual checked={selected} activeClass={meta.switchOn} size="sm" />
        </span>
      </span>

      <span className={`flex min-h-0 flex-1 items-center ${roomy ? "gap-3 py-3" : "gap-2 py-1.5"}`}>
        <span className={`flex min-w-0 flex-wrap items-center ${roomy ? "gap-2" : "gap-1.5"}`}>
          {sources.map((release) => (
            <ReleaseNode key={release.id} release={release} selected={selected} tone={meta.text} roomy={roomy} />
          ))}
        </span>
        <ArrowRight size={roomy ? 20 : 15} className={`shrink-0 ${selected ? meta.text : "text-fg-tertiary/45"}`} />
        <ReleaseNode
          release={survivor}
          target
          selected={selected}
          tone={meta.text}
          finalListens={finalListensOf(candidate)}
          roomy={roomy}
        />
      </span>

      <span className="flex shrink-0 flex-wrap items-center gap-1.5">
        <WarningChips warnings={candidate.warnings} />
        <span className="ml-auto flex shrink-0 items-center gap-1 text-[9px] leading-none text-fg-tertiary">
          <span>−{pluralCount(removedReleaseCount(candidate), "релиз", "релиза", "релизов")}</span>
          <span>·</span>
          <span>+{transferredListensOf(candidate)}♫</span>
          {droppedDuplicatesOf(candidate) > 0 && (
            <>
              <span>·</span>
              <span>−{pluralCount(droppedDuplicatesOf(candidate), "дубль", "дубля", "дублей")}</span>
            </>
          )}
        </span>
      </span>
    </button>
  );
}

function ZonePanel({
  level,
  candidates,
  selected,
  onToggleCandidate,
  onToggleZone,
}: {
  level: DedupLevel;
  candidates: DedupCandidate[];
  selected: Set<string>;
  onToggleCandidate: (id: string) => void;
  onToggleZone: (level: DedupLevel) => void;
}) {
  const meta = ZONE_META[level];
  const zoneAll = zoneCandidates(candidates, level);
  const eligible = zoneEligibleCandidates(candidates, level);
  const eligibleSelected = eligible.filter((candidate) => selected.has(candidate.id)).length;

  return (
    <section
      aria-label={`Зона ${level}: ${meta.label}`}
      className={`relative flex min-h-0 flex-col overflow-hidden rounded-base border-2 p-3 ${
        level === "D" ? "border-double" : ""
      } ${meta.border} ${meta.bg}`}
      style={
        level === "D"
          ? {
              backgroundImage:
                "repeating-linear-gradient(135deg, rgba(212, 96, 96, 0.055) 0 1px, transparent 1px 10px)",
            }
          : undefined
      }
    >
      <span
        aria-hidden="true"
        className={`pointer-events-none absolute -bottom-3 right-2 font-display text-[96px] font-bold leading-none opacity-[0.045] ${meta.text}`}
      >
        {level}
      </span>
      <div className="relative flex shrink-0 items-center gap-2">
        <ZoneMark level={level} size="lg" />
        <span className={`font-display text-base font-semibold leading-none ${meta.text}`}>{level}</span>
        <span className="text-xs font-medium text-fg-secondary">{meta.label}</span>
        <span className="ml-auto flex items-center gap-1.5">
          {zoneAll.length === 0 ? (
            <span className="text-[10px] text-fg-tertiary">нет пар</span>
          ) : eligible.length === 0 ? (
            <span className="inline-flex items-center gap-1 text-[10px] text-warning">
              <Lock size={10} />
              {zoneAll.some((candidate) => selected.has(candidate.id)) ? "вручную" : "заблокировано"}
            </span>
          ) : (
            <>
              <span className="text-[10px] text-fg-tertiary">
                {eligibleSelected}/{eligible.length}
              </span>
              <ToggleSwitch
                checked={eligibleSelected > 0}
                onChange={() => onToggleZone(level)}
                activeClass={meta.switchOn}
                size="sm"
                label={`Включить зону ${level}`}
              />
            </>
          )}
        </span>
      </div>

      <div
        className={`relative mt-2 flex min-h-0 flex-1 flex-col gap-2 ${zoneAll.length === 1 ? "justify-center" : ""}`}
      >
        {zoneAll.map((candidate) => (
          <CandidateNode
            key={candidate.id}
            candidate={candidate}
            selected={selected.has(candidate.id)}
            level={level}
            roomy={zoneAll.length === 1}
            onToggle={() => onToggleCandidate(candidate.id)}
          />
        ))}
        {zoneAll.length === 0 && (
          <div className="flex flex-1 items-center justify-center text-[11px] text-fg-tertiary/50">—</div>
        )}
      </div>
    </section>
  );
}

function FlowGutter({ candidates, selected }: { candidates: DedupCandidate[]; selected: Set<string> }) {
  const activeByLevel = Object.fromEntries(
    ZONE_ORDER.map((level) => [
      level,
      candidates.some((candidate) => candidate.level === level && selected.has(candidate.id)),
    ]),
  ) as Record<DedupLevel, boolean>;
  const hasAny = ZONE_ORDER.some((level) => activeByLevel[level]);
  const yByLevel: Record<DedupLevel, number> = { A: 150, B: 240, C: 480, D: 570 };

  return (
    <div className="relative h-full min-h-0" aria-hidden="true">
      <svg viewBox="0 0 96 720" preserveAspectRatio="none" className="absolute inset-0 h-full w-full">
        {ZONE_ORDER.map((level) => (
          <path
            key={level}
            d={`M 0 ${yByLevel[level]} C 26 ${yByLevel[level]}, 28 360, 48 360`}
            fill="none"
            stroke={ZONE_META[level].stroke}
            strokeWidth={activeByLevel[level] ? 3.4 : 1.4}
            strokeDasharray={activeByLevel[level] ? undefined : "4 5"}
            opacity={activeByLevel[level] ? 1 : 0.25}
            vectorEffect="non-scaling-stroke"
          />
        ))}
        <path
          d="M 48 360 L 86 360"
          fill="none"
          stroke={hasAny ? "var(--color-primary)" : "var(--color-fg-tertiary)"}
          strokeWidth={hasAny ? 4 : 1.5}
          strokeDasharray={hasAny ? undefined : "4 5"}
          opacity={hasAny ? 1 : 0.28}
          vectorEffect="non-scaling-stroke"
        />
        <polygon
          points="84,352 96,360 84,368"
          fill={hasAny ? "var(--color-primary)" : "var(--color-fg-tertiary)"}
          opacity={hasAny ? 1 : 0.28}
        />
      </svg>
      <div
        className={`absolute left-1/2 top-1/2 grid h-11 w-11 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full border-2 bg-bg-secondary shadow-lg ${
          hasAny ? "border-primary text-primary" : "border-border text-fg-tertiary"
        }`}
      >
        <Merge size={18} />
      </div>
    </div>
  );
}

function DiffStat({ label, before, after }: { label: string; before: number; after: number }) {
  const changed = before !== after;
  return (
    <div className="rounded-base border border-border bg-bg px-3 py-2">
      <p className="text-[9px] font-semibold uppercase tracking-wide text-fg-tertiary">{label}</p>
      <p className="mt-1 flex items-baseline gap-1.5 leading-none">
        <span
          className={`font-display text-lg font-semibold ${
            changed ? "text-fg-tertiary line-through decoration-fg-tertiary/50" : "text-fg"
          }`}
        >
          {before}
        </span>
        <ArrowRight size={12} className={changed ? "text-primary" : "text-fg-tertiary/40"} />
        <span className={`font-display text-2xl font-semibold ${changed ? "text-primary" : "text-fg"}`}>{after}</span>
      </p>
    </div>
  );
}

export function VariantA({ scenario }: { scenario: PrototypeScenario }) {
  const info = getScenarioInfo(scenario);
  const candidates = getScenarioCandidates(scenario);
  const [selected, setSelected] = useState<Set<string>>(() => defaultSelectedIds(candidates));
  const [confirmed, setConfirmed] = useState(false);

  const summary = summarize(candidates, selected);
  const before = catalogTotals(candidates);
  const after = catalogAfterTotals(candidates, selected);
  const results = selectedResults(candidates, selected);

  const toggleCandidate = (id: string) => {
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
    setConfirmed(false);
  };

  const toggleZone = (level: DedupLevel) => {
    const eligible = zoneEligibleCandidates(candidates, level);
    if (eligible.length === 0) return;
    setSelected((current) => {
      const next = new Set(current);
      const allSelected = eligible.every((candidate) => next.has(candidate.id));
      for (const candidate of eligible) {
        if (allSelected) next.delete(candidate.id);
        else next.add(candidate.id);
      }
      return next;
    });
    setConfirmed(false);
  };

  const reset = () => {
    setSelected(defaultSelectedIds(candidates));
    setConfirmed(false);
  };

  return (
    <div className="mx-auto flex h-full w-full max-w-[1500px] flex-col px-5 pb-16 pt-11">
      <header className="flex shrink-0 items-end justify-between gap-4 pb-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2 text-[10px] font-semibold uppercase tracking-[0.16em] text-fg-tertiary">
            <span>{info.heading}</span>
            <span className="font-normal normal-case tracking-normal">
              цель: #{info.to.id} {info.to.title}
            </span>
            <MockTag />
          </div>
          <h1 className="mt-1 font-display font-semibold" style={{ fontSize: "32px", lineHeight: 1 }}>
            Что объединить?
          </h1>
        </div>
        <div className="flex shrink-0 items-center gap-3 pb-0.5 text-xs text-fg-secondary">
          <span>
            Выбрано <strong className="font-semibold text-fg">{selected.size}</strong> из {candidates.length}
          </span>
          <button type="button" onClick={reset} className="text-[11px] text-fg-tertiary hover:text-fg">
            Сброс
          </button>
        </div>
      </header>

      <div className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)_96px_384px]">
        <div className="grid min-h-0 grid-cols-2 grid-rows-2 gap-3 pr-3">
          {ZONE_ORDER.map((level) => (
            <ZonePanel
              key={level}
              level={level}
              candidates={candidates}
              selected={selected}
              onToggleCandidate={toggleCandidate}
              onToggleZone={toggleZone}
            />
          ))}
        </div>

        <FlowGutter candidates={candidates} selected={selected} />

        <aside className="flex min-h-0 flex-col rounded-base border border-border bg-bg-secondary p-4">
          <div className="flex shrink-0 items-start justify-between gap-2">
            <div>
              <p className="text-[10px] font-semibold uppercase tracking-[0.16em] text-fg-tertiary">После слияния</p>
              <p className="mt-1 font-display text-lg font-semibold leading-tight">
                {selected.size === 0
                  ? "Пока без изменений"
                  : `В плане: ${pluralCount(selected.size, "группа", "группы", "групп")}`}
              </p>
            </div>
            <div
              className={`grid h-8 w-8 shrink-0 place-items-center rounded-full border ${
                selected.size > 0 ? "border-primary/50 bg-primary/10 text-primary" : "border-border text-fg-tertiary"
              }`}
            >
              <ArrowRight size={16} />
            </div>
          </div>

          <div className="mt-3 grid shrink-0 grid-cols-2 gap-2">
            <DiffStat label="Релизы" before={before.releases} after={after.releases} />
            <DiffStat label="Прослушивания" before={before.listens} after={after.listens} />
          </div>

          <div className="mt-2 flex shrink-0 flex-wrap items-center gap-x-2 gap-y-1 text-[10px] text-fg-tertiary">
            {summary.selectedCount === 0 ? (
              <span>Включите группу — изменения появятся здесь</span>
            ) : (
              <>
                <span>−{pluralCount(summary.removedReleases, "релиз", "релиза", "релизов")}</span>
                <span>·</span>
                <span>
                  +{pluralCount(summary.transferredListens, "прослушивание", "прослушивания", "прослушиваний")} переедет
                </span>
                <span>·</span>
                <span>−{pluralCount(summary.droppedDuplicates, "дубль", "дубля", "дублей")} отбросится</span>
              </>
            )}
          </div>

          <div className="mt-3 flex min-h-0 flex-1 flex-col">
            <p className="shrink-0 text-[10px] font-semibold uppercase tracking-[0.14em] text-fg-tertiary">Цели</p>
            <div className="mt-1.5 flex min-h-0 flex-1 flex-col gap-1.5 overflow-hidden">
              {results.map(({ candidate, survivor, finalListens }) => (
                <div
                  key={candidate.id}
                  className="flex shrink-0 items-center gap-2 rounded-base border border-border bg-bg px-2.5 py-1.5"
                >
                  <MockCover cover={survivor.cover} alt={survivor.title} size={28} />
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-[11px] font-medium leading-tight">{survivor.title}</p>
                    <p className="mt-0.5 text-[9px] leading-none text-fg-tertiary">
                      #{survivor.id} · {finalListens}♫ · +{transferredListensOf(candidate)}♫
                    </p>
                  </div>
                  <span
                    className={`shrink-0 rounded-full border px-1.5 py-0.5 text-[8px] font-semibold uppercase leading-none ${
                      ZONE_META[candidate.level].chip
                    }`}
                  >
                    цель
                  </span>
                </div>
              ))}
              {results.length === 0 && (
                <div className="flex flex-1 items-center justify-center rounded-base border border-dashed border-border p-3 text-center text-[11px] text-fg-tertiary">
                  Ничего не выбрано
                </div>
              )}
            </div>
            {results.length > 0 && results.length < candidates.length && (
              <p className="mt-1.5 shrink-0 text-[10px] text-fg-tertiary">
                Останутся без изменений: {candidates.length - results.length}
              </p>
            )}
          </div>

          <button
            type="button"
            onClick={() => setConfirmed(true)}
            disabled={summary.selectedCount === 0}
            className="mt-3 flex w-full shrink-0 items-center justify-center gap-2 rounded-base bg-primary px-4 py-2.5 text-sm font-medium text-bg transition-colors hover:bg-primary-dim disabled:cursor-not-allowed disabled:opacity-40"
          >
            <Check size={15} />
            Слить выбранное
            {summary.selectedCount > 0 ? ` · ${summary.selectedCount}` : ""}
          </button>
          {confirmed && (
            <p role="status" className="mt-1.5 shrink-0 text-center text-[10px] text-success">
              Mock: применено, ничего не сохранено.
            </p>
          )}
        </aside>
      </div>
    </div>
  );
}
