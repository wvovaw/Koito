import { ArrowRight, Check, ChevronDown, Lock } from "lucide-react";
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

function MiniBlock({
  release,
  target,
  selected,
  tone,
  finalListens,
}: {
  release: MockRelease;
  target?: boolean;
  selected: boolean;
  tone: string;
  finalListens?: number;
}) {
  const listens = target && selected && finalListens !== undefined ? finalListens : release.listens;

  return (
    <span
      className={`flex min-w-0 flex-1 items-center gap-1.5 rounded-base border px-1.5 py-1 ${
        target
          ? selected
            ? `border-current bg-bg ${tone}`
            : "border-success/45 bg-bg text-fg"
          : selected
            ? "border-dashed border-border bg-bg/40 text-fg-secondary opacity-70"
            : "border-border bg-bg-secondary/70 text-fg-secondary"
      }`}
      title={release.title}
    >
      <MockCover cover={release.cover} alt={release.title} size={20} />
      <span className="flex min-w-0 flex-1 flex-col leading-none">
        <span className="flex items-center gap-1">
          <span className={`font-mono text-[10px] font-semibold ${target ? "" : "text-fg"}`}>#{release.id}</span>
          {target && (
            <span className="rounded-full border border-current/35 px-1 py-0.5 text-[7px] font-semibold uppercase leading-none">
              цель
            </span>
          )}
        </span>
        <span className="mt-0.5 truncate text-[8px] leading-none text-fg-tertiary">
          {release.trackCount}т · {listens}♫
        </span>
      </span>
    </span>
  );
}

function CandidateCard({
  candidate,
  selected,
  level,
  onToggle,
}: {
  candidate: DedupCandidate;
  selected: boolean;
  level: DedupLevel;
  onToggle: () => void;
}) {
  const meta = ZONE_META[level];
  const survivor = survivorOf(candidate);
  const sources = removedReleasesOf(candidate);
  const blocked = isBlockedCandidate(candidate);
  const dropped = droppedDuplicatesOf(candidate);

  return (
    <button
      type="button"
      role="switch"
      aria-checked={selected}
      aria-label={`Слить: ${candidate.title}`}
      title={candidate.reason}
      onClick={onToggle}
      className={`relative flex w-full shrink-0 flex-col rounded-base border p-2.5 text-left transition-all ${
        selected
          ? `${meta.activeBorder} ${meta.activeBg}`
          : blocked
            ? "border-warning/35 bg-bg/55 hover:border-warning/60"
            : "border-border bg-bg/50 hover:border-fg-tertiary/60"
      }`}
    >
      <span className="flex items-start gap-2">
        <span className="min-w-0 flex-1">
          <span className={`block truncate text-[11px] font-semibold ${selected ? "text-fg" : "text-fg-secondary"}`}>
            {candidate.shortTitle}
          </span>
          <WarningChips warnings={candidate.warnings} className="mt-1" />
        </span>
        <span className="flex shrink-0 items-center gap-1.5">
          {blocked && <Lock size={10} className="text-warning" />}
          <SwitchVisual checked={selected} activeClass={meta.switchOn} size="sm" />
        </span>
      </span>

      <span className="mt-2 flex min-w-0 items-center gap-1.5">
        {sources.map((release) => (
          <MiniBlock key={release.id} release={release} selected={selected} tone={meta.text} />
        ))}
      </span>

      <span className="my-1 flex items-center gap-1.5 pl-1 text-[9px] leading-none text-fg-tertiary">
        <span className={`h-2.5 w-px ${selected ? meta.switchOn : "bg-border"}`} />
        <ChevronDown size={11} className={selected ? meta.text : "text-fg-tertiary/50"} />
        <span className={selected ? meta.text : "text-fg-tertiary/70"}>{selected ? "переедет" : "без изменений"}</span>
      </span>

      <MiniBlock
        release={survivor}
        target
        selected={selected}
        tone={meta.text}
        finalListens={finalListensOf(candidate)}
      />

      <span className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[9px] leading-none text-fg-tertiary">
        <span>−{pluralCount(removedReleaseCount(candidate), "релиз", "релиза", "релизов")}</span>
        <span>·</span>
        <span>+{transferredListensOf(candidate)}♫</span>
        {dropped > 0 && (
          <>
            <span>·</span>
            <span>−{pluralCount(dropped, "дубль", "дубля", "дублей")}</span>
          </>
        )}
      </span>
    </button>
  );
}

function ZoneColumn({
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
  const shapeClass =
    level === "A"
      ? "rounded-base border-2 border-solid"
      : level === "B"
        ? "rounded-t-[28px] rounded-b-base border-2 border-solid"
        : level === "C"
          ? "rounded-base border-2 border-dashed"
          : "rounded-base border-2 border-double";

  return (
    <section
      aria-label={`Зона ${level}: ${meta.label}`}
      className={`relative flex min-h-0 flex-col overflow-hidden ${shapeClass} ${meta.border} ${meta.bg}`}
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
        className={`pointer-events-none absolute -bottom-4 right-1 font-display text-[112px] font-bold leading-none opacity-[0.055] ${meta.text}`}
      >
        {level}
      </span>

      <div className="relative flex shrink-0 flex-col gap-1.5 px-3 pb-2 pt-3">
        <div className="flex items-center gap-2">
          <ZoneMark level={level} size="lg" />
          <span className={`font-display text-xl font-semibold leading-none ${meta.text}`}>{level}</span>
          <span className="text-[11px] font-medium text-fg-secondary">{meta.label}</span>
          <span className="ml-auto text-[10px] text-fg-tertiary">{zoneAll.length}</span>
        </div>
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[10px] text-fg-tertiary">
          {eligible.length > 0 ? (
            <>
              <ToggleSwitch
                checked={eligibleSelected > 0}
                onChange={() => onToggleZone(level)}
                activeClass={meta.switchOn}
                size="sm"
                label={`Включить зону ${level}`}
              />
              <span>включить зону</span>
              <span className="ml-auto">
                {eligibleSelected}/{eligible.length}
              </span>
            </>
          ) : zoneAll.length === 0 ? (
            <span>нет пар</span>
          ) : (
            <span className="inline-flex items-center gap-1 text-warning">
              <Lock size={10} />
              {zoneAll.some((candidate) => selected.has(candidate.id)) ? "вручную" : "заблокировано"}
            </span>
          )}
        </div>
      </div>

      <div className="relative flex min-h-0 flex-1 flex-col gap-2 overflow-hidden px-2.5 pb-2.5">
        {zoneAll.map((candidate) => (
          <CandidateCard
            key={candidate.id}
            candidate={candidate}
            selected={selected.has(candidate.id)}
            level={level}
            onToggle={() => onToggleCandidate(candidate.id)}
          />
        ))}
      </div>
    </section>
  );
}

function BeforeAfterMetric({ label, before, after }: { label: string; before: number; after: number }) {
  const changed = before !== after;
  return (
    <div className="flex min-w-0 flex-col">
      <span className="text-[9px] font-semibold uppercase tracking-wide text-fg-tertiary">{label}</span>
      <span className="mt-0.5 flex items-baseline gap-1 leading-none">
        <span
          className={`font-display text-base font-semibold ${
            changed ? "text-fg-tertiary line-through decoration-fg-tertiary/50" : "text-fg"
          }`}
        >
          {before}
        </span>
        <ArrowRight size={10} className={changed ? "text-primary" : "text-fg-tertiary/40"} />
        <span className={`font-display text-2xl font-semibold ${changed ? "text-primary" : "text-fg"}`}>{after}</span>
      </span>
    </div>
  );
}

export function VariantC({ scenario }: { scenario: PrototypeScenario }) {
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
      <header className="flex shrink-0 items-end justify-between gap-4 pb-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2 text-[10px] font-semibold uppercase tracking-[0.16em] text-fg-tertiary">
            <span>{info.heading}</span>
            <span className="font-normal normal-case tracking-normal">
              цель: #{info.to.id} {info.to.title}
            </span>
            <MockTag />
          </div>
          <h1 className="mt-1 font-display font-semibold" style={{ fontSize: "32px", lineHeight: 1 }}>
            Включите зоны слияния
          </h1>
        </div>
        <div className="shrink-0 pb-0.5 text-xs text-fg-secondary">
          Выбрано <strong className="font-semibold text-fg">{selected.size}</strong> из {candidates.length}
        </div>
      </header>

      <div className="grid min-h-0 flex-1 grid-cols-4 gap-3">
        {ZONE_ORDER.map((level) => (
          <ZoneColumn
            key={level}
            level={level}
            candidates={candidates}
            selected={selected}
            onToggleCandidate={toggleCandidate}
            onToggleZone={toggleZone}
          />
        ))}
      </div>

      <div className="mt-2 flex shrink-0 items-stretch gap-3 rounded-base border border-border bg-bg-secondary px-4 py-3">
        <div className="flex w-[318px] shrink-0 flex-col justify-center border-r border-border pr-4">
          <p className="text-[9px] font-semibold uppercase tracking-[0.16em] text-fg-tertiary">Было → станет</p>
          <div className="mt-1.5 flex items-end gap-5">
            <BeforeAfterMetric label="Релизы" before={before.releases} after={after.releases} />
            <BeforeAfterMetric label="Прослушивания" before={before.listens} after={after.listens} />
          </div>
          <p className="mt-1.5 text-[10px] leading-none text-fg-secondary" role="status">
            {summary.selectedCount === 0
              ? "Изменений нет — включите карточку или зону"
              : `−${pluralCount(summary.removedReleases, "релиз", "релиза", "релизов")} · +${pluralCount(summary.transferredListens, "прослушивание", "прослушивания", "прослушиваний")} переедет · −${pluralCount(summary.droppedDuplicates, "дубль", "дубля", "дублей")} отбросится`}
          </p>
        </div>

        <div className="flex min-w-0 flex-1 flex-col justify-center border-r border-border px-1">
          <div className="flex items-center justify-between gap-2">
            <p className="text-[9px] font-semibold uppercase tracking-[0.16em] text-fg-tertiary">Цели после слияния</p>
            <span className="text-[10px] text-fg-tertiary">
              {results.length} из {candidates.length}
            </span>
          </div>
          <div className="mt-1.5 flex max-h-[72px] flex-wrap content-start gap-1.5 overflow-hidden">
            {results.map(({ candidate, survivor, finalListens }) => (
              <span
                key={candidate.id}
                title={`${survivor.title} · #${survivor.id}`}
                className={`inline-flex max-w-[240px] items-center gap-1.5 rounded-full border bg-bg py-0.5 pl-0.5 pr-2 ${
                  ZONE_META[candidate.level].border
                }`}
              >
                <MockCover cover={survivor.cover} alt={survivor.title} size={20} className="rounded-full" />
                <span className="shrink-0 font-mono text-[10px] font-semibold">#{survivor.id}</span>
                <span className="truncate text-[10px] text-fg-secondary">{candidate.shortTitle}</span>
                <span className="shrink-0 text-[9px] text-fg-tertiary">{finalListens}♫</span>
              </span>
            ))}
            {results.length === 0 && (
              <span className="inline-flex h-[28px] items-center rounded-full border border-dashed border-border px-3 text-[10px] text-fg-tertiary">
                Ничего не выбрано
              </span>
            )}
          </div>
        </div>

        <div className="flex w-[188px] shrink-0 flex-col justify-center gap-1.5 pl-1">
          <button
            type="button"
            onClick={() => setConfirmed(true)}
            disabled={summary.selectedCount === 0}
            className="flex w-full items-center justify-center gap-1.5 rounded-base bg-primary px-3 py-2 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:cursor-not-allowed disabled:opacity-40"
          >
            <Check size={14} />
            Слить выбранное
            {summary.selectedCount > 0 ? ` · ${summary.selectedCount}` : ""}
          </button>
          <div className="flex items-center justify-between gap-2 text-[10px] text-fg-tertiary">
            <button type="button" onClick={reset} className="hover:text-fg">
              Сброс
            </button>
            {confirmed ? (
              <span role="status" className="text-success">
                Mock: применено
              </span>
            ) : (
              <span>mock · без сохранения</span>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
