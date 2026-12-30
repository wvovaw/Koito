import { AlertTriangle, ArrowRight, Check, ChevronLeft, ChevronRight, Disc3, ListChecks, X } from "lucide-react";
import { useState, type ReactNode } from "react";
import { createPortal } from "react-dom";

import type { MockRelease, PrototypeScenario } from "./prototypeData";

import { getScenarioCandidates, getScenarioInfo } from "./prototypeData";
import { LevelBadge, MockCover, MockTag, TrackStatusBadge } from "./PrototypeShared";
import {
  defaultSelectedIds,
  droppedDuplicatesOf,
  levelTextClass,
  pluralCount,
  pluralRu,
  removedReleaseCount,
  shortMbid,
  summarize,
  summarySentence,
  transferredListensOf,
} from "./prototypeUtils";

interface Props {
  scenario: PrototypeScenario;
  onClose: () => void;
}

function ReleaseLine({ release, survivor }: { release: MockRelease; survivor: boolean }) {
  return (
    <div
      className={`rounded-base border p-3 ${survivor ? "border-success/45 bg-success/[0.05]" : "border-border bg-bg"}`}
    >
      <div className="flex items-start gap-3">
        <MockCover cover={release.cover} alt={release.title} size={48} />
        <div className="min-w-0 flex-1">
          <div className="flex items-start justify-between gap-2">
            <p className="text-sm font-medium leading-snug">{release.title}</p>
            <span
              className={`inline-flex shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-medium leading-none ${
                survivor
                  ? "border-success/50 bg-success/10 text-success"
                  : "border-warning/45 bg-warning/10 text-warning"
              }`}
            >
              {survivor ? "цель" : "уйдёт"}
            </span>
          </div>
          <p className="mt-0.5 text-[11px] text-fg-secondary">
            {release.artist} · #{release.id} · MBID <span className="font-mono">{shortMbid(release.mbid)}</span>
          </p>
          <p className="mt-1 text-[11px] text-fg-secondary">
            {release.uniqueTrackCount
              ? `${release.uniqueTrackCount} уник. / ${release.trackCount} записей`
              : pluralCount(release.trackCount, "трек", "трека", "треков")}{" "}
            · {pluralCount(release.listens, "прослушивание", "прослушивания", "прослушиваний")}
          </p>
          <p className={`mt-1 text-[11px] ${survivor ? "text-success" : "text-fg-secondary"}`}>
            {survivor
              ? "Треки и прослушивания останутся здесь"
              : `Перенесётся ${Math.max(0, release.listens - release.conflicts)} · отбросится ${release.conflicts}`}
          </p>
        </div>
      </div>
    </div>
  );
}

function StatBox({
  label,
  value,
  unit,
  valueClass,
}: {
  label: string;
  value: number;
  unit: string;
  valueClass: string;
}) {
  return (
    <div className="rounded-base border border-border bg-bg px-3 py-2.5">
      <p className="text-[10px] font-semibold uppercase tracking-wide text-fg-tertiary">{label}</p>
      <p className="mt-1 flex items-baseline gap-1.5">
        <span className={`font-display text-2xl font-semibold leading-none ${valueClass}`}>{value}</span>
        <span className="text-[11px] leading-tight text-fg-secondary">{unit}</span>
      </p>
    </div>
  );
}

function TrackColumn({
  title,
  count,
  tone,
  children,
}: {
  title: string;
  count: string;
  tone: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-0 flex-col rounded-base border border-border bg-bg">
      <div className="flex items-center justify-between gap-2 border-b border-border px-2.5 py-1.5">
        <span className="text-[11px] font-semibold text-fg-secondary">{title}</span>
        <span className={`text-[11px] font-semibold ${tone}`}>{count}</span>
      </div>
      <div className="max-h-52 min-h-[72px] space-y-1.5 overflow-y-auto p-1.5">{children}</div>
    </div>
  );
}

export function VariantC({ scenario, onClose }: Props) {
  const info = getScenarioInfo(scenario);
  const candidates = getScenarioCandidates(scenario);
  const [selected, setSelected] = useState<Set<string>>(() => defaultSelectedIds(candidates));
  const [activeId, setActiveId] = useState(candidates[0].id);
  const [confirmed, setConfirmed] = useState(false);

  const active = candidates.find((candidate) => candidate.id === activeId) ?? candidates[0];
  const activeIndex = Math.max(
    0,
    candidates.findIndex((candidate) => candidate.id === active.id),
  );
  const previous = candidates[activeIndex - 1];
  const next = candidates[activeIndex + 1];
  const activeSelected = selected.has(active.id);
  const summary = summarize(candidates, selected);
  const survivor = active.releases.find((release) => release.id === active.survivorId) ?? active.releases[0];
  const sources = active.releases.filter((release) => release.id !== active.survivorId);
  const matchedRows = active.trackRows.filter((row) => row.status !== "unmatched");
  const unmatchedRows = active.trackRows.filter((row) => row.status === "unmatched");

  const toggleSelected = (id: string) => {
    setSelected((current) => {
      const nextSelected = new Set(current);
      if (nextSelected.has(id)) nextSelected.delete(id);
      else nextSelected.add(id);
      return nextSelected;
    });
    setConfirmed(false);
  };

  const resetSelection = () => {
    setSelected(defaultSelectedIds(candidates));
    setConfirmed(false);
  };

  return createPortal(
    <div className="fixed inset-0 z-50 flex flex-col bg-bg">
      <header className="flex shrink-0 items-center justify-between gap-4 border-b border-border px-6 pb-3 pt-14">
        <div className="flex min-w-0 items-center gap-3">
          <div className="grid h-9 w-9 shrink-0 place-items-center rounded-base border border-border bg-bg-secondary text-primary">
            <ListChecks size={18} />
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-display text-xl font-semibold leading-tight">{info.heading}</h2>
              <MockTag />
            </div>
            <p className="mt-0.5 truncate text-xs text-fg-secondary">
              <span className="font-medium text-fg">{info.from.title}</span>
              <span className="text-fg-tertiary"> {info.from.meta} </span>
              <ArrowRight size={11} className="mx-1 inline text-primary" />
              <span className="font-medium text-primary">{info.to.title}</span>
              <span className="text-fg-tertiary"> {info.to.meta}</span>
            </p>
          </div>
        </div>
        <button
          type="button"
          aria-label="Закрыть предпросмотр"
          onClick={onClose}
          className="grid h-8 w-8 shrink-0 place-items-center rounded-base border border-border bg-bg-secondary text-fg-tertiary hover:text-fg"
        >
          <X size={17} />
        </button>
      </header>

      <div className="mx-auto grid min-h-0 w-full max-w-[1280px] flex-1 gap-5 overflow-hidden px-6 pb-20 pt-4 lg:grid-cols-[minmax(0,1fr)_320px]">
        <div className="flex min-h-0 flex-col gap-3">
          <div className="flex shrink-0 items-center gap-1 overflow-x-auto pb-1">
            {candidates.map((candidate) => {
              const isActive = candidate.id === active.id;
              const isSelected = selected.has(candidate.id);
              return (
                <button
                  key={candidate.id}
                  type="button"
                  onClick={() => setActiveId(candidate.id)}
                  aria-pressed={isActive}
                  title={`${candidate.level} ${candidate.confidence}% · ${candidate.title}`}
                  className={`flex shrink-0 items-center gap-1 rounded-full border px-2 py-1 text-[11px] transition-colors ${
                    isActive
                      ? "border-fg bg-bg-tertiary text-fg"
                      : "border-border bg-bg-secondary text-fg-secondary hover:text-fg"
                  }`}
                >
                  <span
                    className={`grid h-3.5 w-3.5 place-items-center rounded-full border ${
                      isSelected ? "border-primary bg-primary text-bg" : "border-fg-tertiary/70 text-transparent"
                    }`}
                  >
                    {isSelected && <Check size={9} strokeWidth={3} />}
                  </span>
                  <span className={`font-semibold ${levelTextClass(candidate.level)}`}>{candidate.level}</span>
                  <span className="max-w-[88px] truncate">{candidate.shortTitle}</span>
                </button>
              );
            })}
          </div>

          <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-base border border-border bg-bg-secondary">
            <div className="min-h-0 flex-1 overflow-y-auto p-5">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="flex min-w-0 flex-1 items-start gap-3">
                  <div className="flex shrink-0 -space-x-2">
                    {active.releases.slice(0, 3).map((release) => (
                      <MockCover
                        key={release.id}
                        cover={release.cover}
                        alt={release.title}
                        size={52}
                        className="ring-2 ring-bg-secondary"
                      />
                    ))}
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <LevelBadge level={active.level} confidence={active.confidence} className="px-2.5 py-1 text-xs" />
                      <span className="text-[11px] text-fg-tertiary">уверенность {active.confidence}%</span>
                    </div>
                    <h2 className="mt-1.5 font-display text-2xl font-semibold leading-tight">{active.title}</h2>
                    <p className="mt-1 max-w-2xl text-xs leading-relaxed text-fg-secondary">{active.reason}</p>
                  </div>
                </div>
                <label className="flex shrink-0 cursor-pointer items-start gap-2 rounded-base border border-border bg-bg px-3 py-2 text-xs font-medium">
                  <input
                    type="checkbox"
                    checked={activeSelected}
                    onChange={() => toggleSelected(active.id)}
                    aria-label={`Слить: ${active.title}`}
                    className="mt-0.5 shrink-0"
                  />
                  <span className="flex flex-col">
                    <span>{activeSelected ? "Включено в план" : "Не включено"}</span>
                    <span className="mt-0.5 text-[10px] font-normal text-fg-tertiary">галочка в плане</span>
                  </span>
                </label>
              </div>

              {active.warnings.length > 0 && (
                <div className="mt-4 flex flex-col gap-2">
                  {active.warnings.map((warning) => (
                    <div
                      key={`${warning.kind}-${warning.title}`}
                      className={`flex items-start gap-2.5 rounded-base border px-3.5 py-2.5 ${
                        warning.blocksAutoSelect ? "border-warning/70 bg-warning/15" : "border-warning/40 bg-warning/10"
                      }`}
                    >
                      <AlertTriangle size={15} className="mt-0.5 shrink-0 text-warning" />
                      <div className="min-w-0">
                        <p className="flex flex-wrap items-center gap-1.5 text-xs font-semibold">
                          <span>{warning.title}</span>
                          {warning.blocksAutoSelect && (
                            <span className="rounded-full bg-warning/20 px-1.5 py-0.5 text-[10px] font-medium text-warning">
                              галочка снята
                            </span>
                          )}
                        </p>
                        <p className="mt-0.5 text-[11px] leading-relaxed text-fg-secondary">{warning.detail}</p>
                      </div>
                    </div>
                  ))}
                </div>
              )}

              <div className="mt-4">
                <p className="mb-1.5 text-[10px] font-semibold uppercase tracking-wider text-fg-tertiary">
                  Если включить в слияние
                </p>
                <div className="grid grid-cols-3 gap-2">
                  <StatBox
                    label="Удалится"
                    value={removedReleaseCount(active)}
                    unit={pluralRu(removedReleaseCount(active), "релиз", "релиза", "релизов")}
                    valueClass={activeSelected ? "text-fg" : "text-fg-tertiary"}
                  />
                  <StatBox
                    label="Перенесётся"
                    value={transferredListensOf(active)}
                    unit={pluralRu(transferredListensOf(active), "прослушивание", "прослушивания", "прослушиваний")}
                    valueClass={activeSelected ? "text-primary" : "text-fg-tertiary"}
                  />
                  <StatBox
                    label="Отбросится"
                    value={droppedDuplicatesOf(active)}
                    unit={pluralRu(droppedDuplicatesOf(active), "дубль", "дубля", "дублей")}
                    valueClass={activeSelected ? "text-warning" : "text-fg-tertiary"}
                  />
                </div>
              </div>

              <div className="mt-4">
                <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">Релизы</p>
                <div className="grid items-start gap-3 md:grid-cols-[minmax(0,1fr)_32px_minmax(0,1fr)]">
                  <div>
                    <p className="mb-1.5 text-[11px] font-medium text-warning">
                      Уйдут из каталога · {pluralCount(sources.length, "релиз", "релиза", "релизов")}
                    </p>
                    <div className="flex flex-col gap-2">
                      {sources.map((release) => (
                        <ReleaseLine key={release.id} release={release} survivor={false} />
                      ))}
                    </div>
                  </div>
                  <div className="flex items-center justify-center">
                    <div className="grid h-8 w-8 place-items-center rounded-full border border-border bg-bg text-primary">
                      <ArrowRight size={16} />
                    </div>
                  </div>
                  <div>
                    <p className="mb-1.5 text-[11px] font-medium text-success">Останется целью</p>
                    <ReleaseLine release={survivor} survivor />
                  </div>
                </div>
              </div>

              <div className="mt-4">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">Что с треками</p>
                  <span className="text-[10px] text-fg-tertiary">
                    {pluralCount(active.trackRows.length, "строка", "строки", "строк")} в разборе
                  </span>
                </div>
                <div className="grid gap-2 md:grid-cols-3">
                  <TrackColumn
                    title="Сопоставленные"
                    count={
                      active.duplicateEntries > 0
                        ? `${active.matchedTracks} + ${pluralCount(active.duplicateEntries, "дубль", "дубля", "дублей")}`
                        : String(active.matchedTracks)
                    }
                    tone="text-success"
                  >
                    {matchedRows.length === 0 ? (
                      <p className="px-2 py-4 text-center text-[11px] text-fg-tertiary">Нет совпавших треков</p>
                    ) : (
                      matchedRows.map((row) => (
                        <div
                          key={row.key}
                          className="rounded-base border border-border/70 bg-bg-secondary/40 px-2 py-1.5"
                        >
                          <div className="flex items-start justify-between gap-1.5">
                            <p className="min-w-0 text-[11px] leading-snug text-fg-secondary">
                              <span className="font-mono text-[10px] text-fg-tertiary">#{row.releaseId}</span>{" "}
                              {row.title}
                            </p>
                            <TrackStatusBadge status={row.status} />
                          </div>
                          {row.targetTitle && (
                            <p className="mt-0.5 truncate text-[11px] text-fg" title={row.targetTitle}>
                              → {row.targetTitle}
                            </p>
                          )}
                          {row.note && row.status !== "fuzzy" && (
                            <p className="mt-0.5 text-[10px] text-fg-tertiary">{row.note}</p>
                          )}
                        </div>
                      ))
                    )}
                  </TrackColumn>

                  <TrackColumn title="Несопоставленные" count={String(active.unmatchedTracks)} tone="text-warning">
                    {unmatchedRows.length === 0 ? (
                      <p className="px-2 py-4 text-center text-[11px] text-fg-tertiary">
                        Все треки источника сопоставлены
                      </p>
                    ) : (
                      unmatchedRows.map((row) => (
                        <div key={row.key} className="rounded-base border border-warning/35 bg-warning/10 px-2 py-1.5">
                          <div className="flex items-start justify-between gap-1.5">
                            <p className="min-w-0 text-[11px] leading-snug text-fg">
                              <span className="font-mono text-[10px] text-fg-tertiary">#{row.releaseId}</span>{" "}
                              {row.title}
                            </p>
                            <TrackStatusBadge status={row.status} />
                          </div>
                          <p className="mt-0.5 text-[10px] text-fg-tertiary">
                            {row.note ?? "перенесётся в цель как бонус"}
                          </p>
                        </div>
                      ))
                    )}
                  </TrackColumn>

                  <TrackColumn title="Бонус-треки в цели" count={String(active.bonusTracks)} tone="text-info">
                    <div className="flex h-full min-h-[72px] flex-col items-center justify-center gap-1 px-2 py-3 text-center">
                      <Disc3 size={20} className="text-info" />
                      <p className="font-display text-2xl font-semibold leading-none text-info">{active.bonusTracks}</p>
                      <p className="text-[11px] leading-snug text-fg-secondary">
                        {pluralRu(active.bonusTracks, "трек есть", "трека есть", "треков есть")} только в цели
                      </p>
                      <p className="text-[10px] leading-snug text-fg-tertiary">
                        Они останутся в целевом релизе без изменений.
                      </p>
                      {active.unmatchedTracks > 0 && (
                        <p className="mt-1 rounded-base border border-warning/35 bg-warning/10 px-2 py-1 text-[10px] leading-snug text-warning">
                          + {pluralCount(active.unmatchedTracks, "трек", "трека", "треков")} из источника перенесутся
                          бонусом
                        </p>
                      )}
                    </div>
                  </TrackColumn>
                </div>
              </div>
            </div>

            <div className="flex shrink-0 items-center justify-between gap-3 border-t border-border px-5 py-3">
              <span className="text-[11px] text-fg-tertiary">
                Кандидат {activeIndex + 1} из {candidates.length}
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={!previous}
                  onClick={() => previous && setActiveId(previous.id)}
                  className="inline-flex items-center gap-1 rounded-base border border-border px-3 py-1.5 text-xs text-fg-secondary hover:text-fg disabled:cursor-not-allowed disabled:opacity-35"
                >
                  <ChevronLeft size={14} />
                  Назад
                </button>
                <button
                  type="button"
                  disabled={!next}
                  onClick={() => next && setActiveId(next.id)}
                  className="inline-flex items-center gap-1 rounded-base border border-border px-3 py-1.5 text-xs text-fg-secondary hover:text-fg disabled:cursor-not-allowed disabled:opacity-35"
                >
                  Следующий
                  <ChevronRight size={14} />
                </button>
              </div>
            </div>
          </div>
        </div>

        <aside className="flex min-h-0 flex-col rounded-base border border-border bg-bg-secondary p-4">
          <div className="flex shrink-0 items-center justify-between gap-2">
            <h3 className="font-display text-base font-semibold leading-none">План слияния</h3>
            <span className="text-[11px] text-fg-tertiary">
              {selected.size} из {candidates.length}
            </span>
          </div>
          <p className="mt-1 shrink-0 text-[11px] leading-snug text-fg-tertiary">
            Меняйте галочки — итог внизу пересчитается.
          </p>

          <div className="mt-3 min-h-0 flex-1 space-y-1 overflow-y-auto pr-0.5">
            {candidates.map((candidate) => {
              const isActive = candidate.id === active.id;
              const warningCount = candidate.warnings.length;
              return (
                <div
                  key={candidate.id}
                  className={`flex items-start gap-2 rounded-base border px-2 py-1.5 transition-colors ${
                    isActive ? "border-fg-tertiary/70 bg-bg-tertiary/55" : "border-transparent hover:bg-bg-tertiary/30"
                  }`}
                >
                  <input
                    type="checkbox"
                    checked={selected.has(candidate.id)}
                    onChange={() => toggleSelected(candidate.id)}
                    aria-label={`Слить: ${candidate.title}`}
                    className="mt-0.5 shrink-0"
                  />
                  <button
                    type="button"
                    onClick={() => setActiveId(candidate.id)}
                    aria-pressed={isActive}
                    className="min-w-0 flex-1 text-left"
                  >
                    <span className="flex items-center gap-1.5">
                      <span
                        className={`shrink-0 font-display text-xs font-semibold ${levelTextClass(candidate.level)}`}
                      >
                        {candidate.level}
                      </span>
                      <span className="truncate text-xs font-medium">{candidate.shortTitle}</span>
                      {warningCount > 0 && (
                        <AlertTriangle
                          size={11}
                          className="ml-auto shrink-0 text-warning"
                          aria-label={`Предупреждений: ${warningCount}`}
                        />
                      )}
                    </span>
                    <span className="mt-0.5 block text-[10px] text-fg-tertiary">
                      {pluralCount(removedReleaseCount(candidate), "релиз", "релиза", "релизов")} ·{" "}
                      {pluralCount(transferredListensOf(candidate), "прослушивание", "прослушивания", "прослушиваний")}
                    </span>
                  </button>
                </div>
              );
            })}
          </div>

          <div className="mt-3 shrink-0 border-t border-border pt-3">
            <p className="text-[10px] font-semibold uppercase tracking-wider text-fg-tertiary">
              Итог перед подтверждением
            </p>
            <p role="status" className="mt-1 text-sm font-medium leading-relaxed">
              {summarySentence(summary)}
            </p>
            <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-[10px] text-fg-tertiary">
              <span>Релизов: {summary.removedReleases}</span>
              <span>Прослушиваний: {summary.transferredListens}</span>
              <span>Дублей: {summary.droppedDuplicates}</span>
            </div>
          </div>

          <button
            type="button"
            onClick={resetSelection}
            className="mt-2 shrink-0 self-start text-[11px] font-medium text-primary hover:underline"
          >
            Сбросить к рекомендованным
          </button>
          <button
            type="button"
            disabled={selected.size === 0}
            onClick={() => setConfirmed(true)}
            className="mt-2 w-full shrink-0 rounded-base bg-primary px-4 py-2.5 text-sm font-medium text-bg transition-colors hover:bg-primary-dim disabled:cursor-not-allowed disabled:opacity-40"
          >
            Слить выбранное
          </button>
          {confirmed && (
            <p role="status" className="mt-2 shrink-0 text-[11px] leading-snug text-success">
              Mock: подтверждение получено, ничего не сохранено.
            </p>
          )}
        </aside>
      </div>
    </div>,
    document.body,
  );
}
