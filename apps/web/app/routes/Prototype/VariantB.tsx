import { ArrowRight, Check, Lock } from "lucide-react";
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
  pluralRu,
  removedReleaseCount,
  removedReleasesOf,
  summarize,
  survivorOf,
  totalListensOf,
  transferredListensOf,
  ZONE_META,
  ZONE_ORDER,
  zoneCandidates,
  zoneEligibleCandidates,
} from "./prototypeUtils";

function BeforeRelease({
  release,
  target,
  active,
  tone,
}: {
  release: MockRelease;
  target: boolean;
  active: boolean;
  tone: string;
}) {
  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1 rounded-base border px-1.5 py-1 ${
        target
          ? active
            ? `border-current bg-bg ${tone}`
            : "border-success/45 bg-bg text-fg"
          : active
            ? "border-dashed border-border bg-bg/40 text-fg-secondary opacity-65"
            : "border-border bg-bg-secondary/80 text-fg-secondary"
      }`}
      title={release.title}
    >
      <MockCover cover={release.cover} alt={release.title} size={18} />
      <span className="flex flex-col leading-none">
        <span className={`font-mono text-[10px] font-semibold ${target ? "" : "text-fg"}`}>#{release.id}</span>
        <span className="mt-0.5 whitespace-nowrap text-[8px] leading-none text-fg-tertiary">
          {release.trackCount}т · {release.listens}♫
        </span>
      </span>
      {target && (
        <span className="ml-0.5 rounded-full border border-current/35 px-1 py-0.5 text-[7px] font-semibold uppercase leading-none">
          цель
        </span>
      )}
    </span>
  );
}

function Connector({ sources, active, color }: { sources: number; active: boolean; color: string }) {
  const ys = sources >= 2 ? [12, 34] : [23];
  const stroke = active ? color : "var(--color-fg-tertiary)";

  return (
    <svg width="86" height="46" viewBox="0 0 86 46" className="mx-auto shrink-0" aria-hidden="true">
      {ys.map((y) => (
        <path
          key={`source-${y}`}
          d={`M 2 ${y} C 22 ${y}, 24 23, 42 23`}
          fill="none"
          stroke={stroke}
          strokeWidth={active ? 2.4 : 1.3}
          strokeDasharray={active ? undefined : "4 4"}
          opacity={active ? 0.95 : 0.35}
        />
      ))}
      <path
        d="M 42 23 L 68 23"
        fill="none"
        stroke={stroke}
        strokeWidth={active ? 2.4 : 1.3}
        strokeDasharray={active ? undefined : "4 4"}
        opacity={active ? 0.95 : 0.35}
      />
      <circle
        cx="42"
        cy="23"
        r={active ? 3 : 2.5}
        fill={active ? color : "none"}
        stroke={stroke}
        strokeOpacity={active ? 1 : 0.4}
      />
      {active && <polygon points="66,17 77,23 66,29" fill={color} />}
    </svg>
  );
}

function ZoneBand({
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
      className={`flex shrink-0 flex-col rounded-base border px-2 py-1.5 ${
        level === "D" ? "border-2 border-double" : ""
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
      <div className="flex shrink-0 items-center gap-2 px-1">
        <ZoneMark level={level} />
        <span className={`text-[11px] font-semibold ${meta.text}`}>{level}</span>
        <span className="text-[10px] text-fg-secondary">{meta.label}</span>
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

      <div className="mt-1 flex flex-col gap-1">
        {zoneAll.map((candidate) => {
          const active = selected.has(candidate.id);
          const survivor = survivorOf(candidate);
          const sources = removedReleasesOf(candidate);
          const blocked = isBlockedCandidate(candidate);
          const dropped = droppedDuplicatesOf(candidate);
          const finalListens = finalListensOf(candidate);
          const sourceCount = sources.length;

          return (
            <div
              key={candidate.id}
              className="grid min-h-[64px] grid-cols-[minmax(0,1fr)_86px_minmax(0,1fr)] items-center rounded-base bg-bg/30 px-1 py-1"
            >
              <button
                type="button"
                role="switch"
                aria-checked={active}
                aria-label={`Слить: ${candidate.title}`}
                title={candidate.reason}
                onClick={() => onToggleCandidate(candidate.id)}
                className={`flex min-w-0 items-center gap-2 rounded-base px-1.5 py-1 text-left transition-colors hover:bg-bg-tertiary/35 ${
                  active ? "opacity-100" : "opacity-80 hover:opacity-100"
                }`}
              >
                <SwitchVisual checked={active} activeClass={meta.switchOn} size="sm" />
                <span className="min-w-0 flex-1">
                  <span className="flex flex-wrap items-center gap-1.5">
                    <span className={`truncate text-[11px] font-semibold ${active ? "text-fg" : "text-fg-secondary"}`}>
                      {candidate.shortTitle}
                    </span>
                    {blocked && <Lock size={10} className="shrink-0 text-warning" />}
                    <WarningChips warnings={candidate.warnings} />
                  </span>
                  <span className="mt-1 flex flex-wrap items-center gap-1">
                    {candidate.releases.map((release) => (
                      <BeforeRelease
                        key={release.id}
                        release={release}
                        target={release.id === candidate.survivorId}
                        active={active}
                        tone={meta.text}
                      />
                    ))}
                  </span>
                </span>
              </button>

              <Connector sources={sourceCount} active={active} color={meta.stroke} />

              <div className="flex min-w-0 items-center gap-2 pl-1">
                {active ? (
                  <>
                    <div
                      className={`flex min-w-0 flex-1 items-center gap-2 rounded-base border bg-bg px-2 py-1.5 ${meta.activeBorder}`}
                    >
                      <MockCover cover={survivor.cover} alt={survivor.title} size={30} />
                      <div className="min-w-0">
                        <p className="truncate text-xs font-medium leading-tight">{survivor.title}</p>
                        <p className="mt-0.5 text-[9px] leading-none text-fg-tertiary">
                          #{survivor.id} · {survivor.trackCount}т · {finalListens}♫{" "}
                          <span className={meta.text}>цель</span>
                        </p>
                      </div>
                    </div>
                    <span
                      className={`shrink-0 rounded-full border px-1.5 py-0.5 text-[9px] font-medium leading-none ${meta.chip}`}
                    >
                      −{removedReleaseCount(candidate)}
                    </span>
                    <span className="shrink-0 rounded-full border border-success/40 bg-success/10 px-1.5 py-0.5 text-[9px] font-medium leading-none text-success">
                      +{transferredListensOf(candidate)}♫
                    </span>
                    {dropped > 0 && (
                      <span className="shrink-0 rounded-full border border-warning/40 bg-warning/10 px-1.5 py-0.5 text-[9px] font-medium leading-none text-warning">
                        −{dropped}♫
                      </span>
                    )}
                  </>
                ) : (
                  <div className="flex min-w-0 flex-1 items-center gap-2 rounded-base border border-dashed border-border/80 bg-bg/25 px-2.5 py-1.5 text-[10px] text-fg-tertiary">
                    <span className="flex shrink-0 -space-x-1.5">
                      {candidate.releases.map((release) => (
                        <MockCover
                          key={release.id}
                          cover={release.cover}
                          alt={release.title}
                          size={18}
                          className="ring-1 ring-bg"
                        />
                      ))}
                    </span>
                    <span className="truncate">
                      {pluralCount(candidate.releases.length, "релиз", "релиза", "релизов")} останутся как есть ·{" "}
                      {totalListensOf(candidate)}♫
                    </span>
                  </div>
                )}
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}

export function VariantB({ scenario }: { scenario: PrototypeScenario }) {
  const info = getScenarioInfo(scenario);
  const candidates = getScenarioCandidates(scenario);
  const [selected, setSelected] = useState<Set<string>>(() => defaultSelectedIds(candidates));
  const [confirmed, setConfirmed] = useState(false);

  const summary = summarize(candidates, selected);
  const before = catalogTotals(candidates);
  const after = catalogAfterTotals(candidates, selected);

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
            Что переедет в цель?
          </h1>
        </div>
        <div className="flex shrink-0 items-center gap-3 pb-0.5 text-[10px] text-fg-secondary">
          {ZONE_ORDER.map((level) => (
            <span key={level} className="inline-flex items-center gap-1.5">
              <ZoneMark level={level} />
              <span className={ZONE_META[level].text}>{level}</span>
              <span className="text-fg-tertiary">{ZONE_META[level].label}</span>
            </span>
          ))}
        </div>
      </header>

      <div className="grid shrink-0 grid-cols-[minmax(0,1fr)_86px_minmax(0,1fr)] items-center px-3 pb-1 text-[10px] font-semibold uppercase tracking-[0.14em] text-fg-tertiary">
        <span>
          Сейчас · {pluralCount(before.releases, "релиз", "релиза", "релизов")} · {before.listens}♫
        </span>
        <span className="text-center">→</span>
        <span className="text-right">
          После · {pluralCount(after.releases, "релиз", "релиза", "релизов")} · {after.listens}♫
        </span>
      </div>

      <div className="flex min-h-0 flex-1 flex-col justify-center gap-2 overflow-hidden">
        {ZONE_ORDER.map((level) => (
          <ZoneBand
            key={level}
            level={level}
            candidates={candidates}
            selected={selected}
            onToggleCandidate={toggleCandidate}
            onToggleZone={toggleZone}
          />
        ))}
      </div>

      <footer className="mt-2 flex shrink-0 items-center justify-between gap-3 rounded-base border border-border bg-bg-secondary px-4 py-2.5">
        <div
          className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-fg-secondary"
          role="status"
        >
          <span className="font-medium text-fg">Сейчас → После</span>
          <span>
            <strong className="font-display text-base">{before.releases}</strong>
            <ArrowRight size={11} className="mx-1 inline text-fg-tertiary" />
            <strong className="font-display text-base text-primary">{after.releases}</strong>{" "}
            {pluralRu(after.releases, "релиз", "релиза", "релизов")}
          </span>
          <span>
            <strong>{before.listens}</strong>
            <ArrowRight size={11} className="mx-1 inline text-fg-tertiary" />
            <strong className="text-primary">{after.listens}</strong>♫
          </span>
          <span className="text-fg-tertiary">·</span>
          {summary.selectedCount === 0 ? (
            <span>Изменений нет — включите группу</span>
          ) : (
            <>
              <span>−{pluralCount(summary.removedReleases, "релиз", "релиза", "релизов")}</span>
              <span>
                +{pluralCount(summary.transferredListens, "прослушивание", "прослушивания", "прослушиваний")} переедет
              </span>
              <span>−{pluralCount(summary.droppedDuplicates, "дубль", "дубля", "дублей")} отбросится</span>
            </>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {confirmed && (
            <span role="status" className="text-[10px] text-success">
              Mock: применено
            </span>
          )}
          <button type="button" onClick={reset} className="px-1.5 py-1 text-[11px] text-fg-tertiary hover:text-fg">
            Сброс
          </button>
          <button
            type="button"
            onClick={() => setConfirmed(true)}
            disabled={summary.selectedCount === 0}
            className="inline-flex items-center justify-center gap-1.5 rounded-base bg-primary px-4 py-2 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:cursor-not-allowed disabled:opacity-40"
          >
            <Check size={14} />
            Слить выбранное
            {summary.selectedCount > 0 ? ` · ${summary.selectedCount}` : ""}
          </button>
        </div>
      </footer>
    </div>
  );
}
