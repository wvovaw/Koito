import { AlertTriangle, ArrowLeftRight, ArrowRight, Disc3, X } from "lucide-react";
import { useState } from "react";
import { createPortal } from "react-dom";

import { Button } from "~/shared/ui/Button";

import type { DedupCandidate, DedupWarning, PrototypeScenario } from "./prototypeData";

import { getScenarioCandidates, getScenarioInfo, WARNING_KIND_LABEL } from "./prototypeData";
import { LevelBadge, MockCover, MockTag, TrackStatusBadge } from "./PrototypeShared";
import {
  defaultSelectedIds,
  droppedDuplicatesOf,
  pluralCount,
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

function warningSummary(warnings: DedupWarning[]): string | null {
  if (warnings.length === 0) return null;
  const first = WARNING_KIND_LABEL[warnings[0].kind];
  return warnings.length > 1 ? `${first} +${warnings.length - 1}` : first;
}

export function VariantB({ scenario, onClose }: Props) {
  const info = getScenarioInfo(scenario);
  const candidates = getScenarioCandidates(scenario);
  const [selected, setSelected] = useState<Set<string>>(() => defaultSelectedIds(candidates));
  const [activeId, setActiveId] = useState(candidates[0].id);
  const [confirmed, setConfirmed] = useState(false);

  const active = candidates.find((candidate) => candidate.id === activeId) ?? candidates[0];
  const activeSelected = selected.has(active.id);
  const summary = summarize(candidates, selected);

  const toggleSelected = (id: string) => {
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
    setConfirmed(false);
  };

  const resetSelection = () => {
    setSelected(defaultSelectedIds(candidates));
    setConfirmed(false);
  };

  const selectCandidate = (candidate: DedupCandidate) => {
    setActiveId(candidate.id);
  };

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/90 p-4 sm:p-6">
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Предпросмотр дублей релизов"
        className="relative flex h-[min(86vh,820px)] w-full max-w-[1200px] flex-col overflow-hidden rounded-base border border-border bg-bg-secondary shadow-2xl"
      >
        <button
          type="button"
          aria-label="Закрыть предпросмотр"
          onClick={onClose}
          className="absolute right-3 top-3 z-10 grid h-7 w-7 place-items-center rounded-base text-fg-tertiary hover:bg-bg-tertiary hover:text-fg"
        >
          <X size={17} />
        </button>

        <header className="flex shrink-0 items-center gap-3 border-b border-border px-5 py-3.5 pr-12">
          <div className="grid h-8 w-8 shrink-0 place-items-center rounded-base border border-border bg-bg text-primary">
            <ArrowLeftRight size={16} />
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-display text-lg font-semibold leading-tight">{info.modalTitle}</h2>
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
          <div className="hidden shrink-0 items-center gap-1 text-[11px] text-fg-tertiary sm:flex">
            <span>
              Выбрано <strong className="font-semibold text-fg">{selected.size}</strong> из {candidates.length}
            </span>
          </div>
        </header>

        <div className="grid min-h-0 flex-1 md:grid-cols-[340px_minmax(0,1fr)]">
          <aside className="flex min-h-0 flex-col border-b border-border bg-bg/35 md:border-b-0 md:border-r">
            <div className="shrink-0 border-b border-border px-4 py-3">
              <div className="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">
                <span>Кандидаты</span>
                <span>
                  {selected.size} / {candidates.length}
                </span>
              </div>
              <div className="mt-2 h-1 overflow-hidden rounded-full bg-bg-tertiary">
                <div
                  className="h-full rounded-full bg-primary transition-[width]"
                  style={{ width: `${(selected.size / candidates.length) * 100}%` }}
                />
              </div>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto p-2">
              <div className="flex flex-col gap-1">
                {candidates.map((candidate) => {
                  const isActive = candidate.id === active.id;
                  const warnings = warningSummary(candidate.warnings);
                  return (
                    <div
                      key={candidate.id}
                      className={`rounded-base border p-2.5 transition-colors ${
                        isActive
                          ? "border-fg-tertiary/70 bg-bg-tertiary/55"
                          : "border-transparent hover:bg-bg-tertiary/30"
                      }`}
                    >
                      <div className="flex items-start gap-2.5">
                        <input
                          type="checkbox"
                          checked={selected.has(candidate.id)}
                          onChange={() => toggleSelected(candidate.id)}
                          aria-label={`Слить: ${candidate.title}`}
                          className="mt-0.5 shrink-0"
                        />
                        <button
                          type="button"
                          onClick={() => selectCandidate(candidate)}
                          aria-pressed={isActive}
                          className="min-w-0 flex-1 text-left"
                        >
                          <span className="flex flex-wrap items-center gap-1.5">
                            <LevelBadge
                              level={candidate.level}
                              confidence={candidate.confidence}
                              className="px-1.5 py-0.5 text-[10px]"
                            />
                            <span className="truncate text-sm font-medium">{candidate.shortTitle}</span>
                          </span>
                          <span className="mt-1 block text-[11px] leading-snug text-fg-secondary line-clamp-2">
                            {candidate.reason}
                          </span>
                          <span className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[10px] text-fg-tertiary">
                            <span>
                              {pluralCount(removedReleaseCount(candidate), "релиз", "релиза", "релизов")} к удалению
                            </span>
                            {warnings && (
                              <span className="inline-flex items-center gap-1 text-warning">
                                <AlertTriangle size={10} />
                                {warnings}
                              </span>
                            )}
                          </span>
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>

            <div className="shrink-0 border-t border-border px-4 py-3 text-[11px] leading-relaxed text-fg-tertiary">
              A/B отмечены заранее, кроме конфликтов MBID и состава артистов; C/D — вручную.
              <button
                type="button"
                onClick={resetSelection}
                className="mt-1 block font-medium text-primary hover:underline"
              >
                Сбросить к рекомендованным
              </button>
            </div>
          </aside>

          <section className="flex min-h-0 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <LevelBadge level={active.level} confidence={active.confidence} className="px-2.5 py-1 text-xs" />
                    <span className="text-[11px] text-fg-tertiary">уверенность {active.confidence}%</span>
                  </div>
                  <h2 className="mt-1.5 font-display text-xl font-semibold leading-tight">{active.title}</h2>
                  <p className="mt-0.5 text-xs leading-relaxed text-fg-secondary">{active.reason}</p>
                </div>
                <label className="flex shrink-0 cursor-pointer items-center gap-2 rounded-base border border-border bg-bg px-3 py-2 text-xs font-medium">
                  <input
                    type="checkbox"
                    checked={activeSelected}
                    onChange={() => toggleSelected(active.id)}
                    aria-label={`Слить: ${active.title}`}
                  />
                  <span>{activeSelected ? "Включено в план" : "Не включено"}</span>
                </label>
              </div>

              <div className="mt-2 flex flex-wrap gap-1.5">
                {active.edges.map((edge) => (
                  <span
                    key={`${edge.fromId}-${edge.toId}`}
                    className="inline-flex items-center gap-1.5 rounded-base border border-border bg-bg px-2 py-1 text-[11px]"
                  >
                    <span className="font-mono text-fg-tertiary">
                      #{edge.fromId} ↔ #{edge.toId}
                    </span>
                    <LevelBadge level={edge.level} confidence={edge.confidence} className="px-1.5 py-0 text-[10px]" />
                    <span className="text-fg-secondary">{edge.note}</span>
                  </span>
                ))}
              </div>

              {active.warnings.length > 0 && (
                <div className="mt-3 flex flex-col gap-2">
                  {active.warnings.map((warning) => (
                    <div
                      key={`${warning.kind}-${warning.title}`}
                      className={`flex items-start gap-2.5 rounded-base border px-3 py-2 ${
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
                <div className="mb-2 flex items-center justify-between gap-2">
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">Релизы</p>
                  <span className="text-[10px] text-fg-tertiary">
                    {pluralCount(active.releases.length, "релиз", "релиза", "релизов")} в группе
                  </span>
                </div>
                <div className="overflow-hidden rounded-base border border-border bg-bg">
                  {active.releases.map((release, index) => {
                    const isSurvivor = release.id === active.survivorId;
                    const transferred = Math.max(0, release.listens - release.conflicts);
                    return (
                      <div
                        key={release.id}
                        className={`flex flex-wrap items-center gap-3 px-3 py-2.5 ${
                          index > 0 ? "border-t border-border/70" : ""
                        } ${isSurvivor ? "bg-success/[0.04]" : ""}`}
                      >
                        <MockCover cover={release.cover} alt={release.title} size={40} />
                        <div className="min-w-[180px] flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-medium leading-snug">{release.title}</span>
                            <span
                              className={`inline-flex shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-medium leading-none ${
                                isSurvivor
                                  ? "border-success/50 bg-success/10 text-success"
                                  : "border-warning/45 bg-warning/10 text-warning"
                              }`}
                            >
                              {isSurvivor ? "останется" : "уйдёт"}
                            </span>
                          </div>
                          <p className="mt-0.5 text-[11px] text-fg-secondary">
                            {release.artist} · #{release.id} · MBID{" "}
                            <span className="font-mono">{shortMbid(release.mbid)}</span>
                          </p>
                        </div>
                        <div className="flex shrink-0 flex-wrap items-center gap-4 text-[11px]">
                          <div>
                            <p className="text-fg-tertiary">Треки</p>
                            <p className="font-medium">
                              {release.uniqueTrackCount
                                ? `${release.uniqueTrackCount} уник. / ${release.trackCount}`
                                : release.trackCount}
                            </p>
                          </div>
                          <div>
                            <p className="text-fg-tertiary">Прослушивания</p>
                            <p className="font-medium">{release.listens}</p>
                          </div>
                          <div className="min-w-[136px]">
                            <p className="text-fg-tertiary">{isSurvivor ? "Роль" : "Перенос"}</p>
                            <p className={isSurvivor ? "font-medium text-success" : "font-medium text-fg"}>
                              {isSurvivor
                                ? "останется целью"
                                : `${transferred} перейдёт · ${release.conflicts} отбросится`}
                            </p>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>

              <div className="mt-4">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">
                    Что произойдёт с треками
                  </p>
                  <span className="text-[10px] text-fg-tertiary">сопоставление с целевым релизом</span>
                </div>

                <div className="flex flex-wrap gap-2">
                  <div className="min-w-[110px] flex-1 rounded-base border border-border bg-bg px-3 py-2">
                    <p className="font-display text-lg font-semibold leading-none text-success">
                      {active.matchedTracks}
                    </p>
                    <p className="mt-1 text-[10px] uppercase tracking-wide text-fg-tertiary">Сопоставлено</p>
                  </div>
                  <div className="min-w-[110px] flex-1 rounded-base border border-border bg-bg px-3 py-2">
                    <p className="font-display text-lg font-semibold leading-none text-warning">
                      {active.unmatchedTracks}
                    </p>
                    <p className="mt-1 text-[10px] uppercase tracking-wide text-fg-tertiary">Не сопоставлено</p>
                  </div>
                  <div className="min-w-[110px] flex-1 rounded-base border border-border bg-bg px-3 py-2">
                    <p className="font-display text-lg font-semibold leading-none text-info">{active.bonusTracks}</p>
                    <p className="mt-1 text-[10px] uppercase tracking-wide text-fg-tertiary">Бонус в цели</p>
                  </div>
                  {active.duplicateEntries > 0 && (
                    <div className="min-w-[110px] flex-1 rounded-base border border-border bg-bg px-3 py-2">
                      <p className="font-display text-lg font-semibold leading-none text-warning">
                        {active.duplicateEntries}
                      </p>
                      <p className="mt-1 text-[10px] uppercase tracking-wide text-fg-tertiary">Дублей в источнике</p>
                    </div>
                  )}
                </div>

                <div className="mt-2 overflow-hidden rounded-base border border-border bg-bg">
                  <div className="grid grid-cols-[minmax(0,1fr)_24px_minmax(0,1fr)_118px] gap-2 border-b border-border bg-bg-secondary/60 px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-fg-tertiary">
                    <span>Источник</span>
                    <span />
                    <span>Цель</span>
                    <span className="text-right">Статус</span>
                  </div>
                  <div className="max-h-[220px] overflow-y-auto">
                    {active.trackRows.map((row) => (
                      <div
                        key={row.key}
                        className="grid grid-cols-[minmax(0,1fr)_24px_minmax(0,1fr)_118px] items-center gap-2 border-b border-border/60 px-3 py-1.5 text-[11px] last:border-b-0"
                      >
                        <span className="flex min-w-0 items-center gap-1.5">
                          <span className="shrink-0 font-mono text-[10px] text-fg-tertiary">#{row.releaseId}</span>
                          <span
                            className="truncate text-fg-secondary"
                            title={row.note ? `${row.title} — ${row.note}` : row.title}
                          >
                            {row.title}
                          </span>
                        </span>
                        <ArrowRight size={12} className="text-fg-tertiary" />
                        <span className={`truncate ${row.targetTitle ? "text-fg" : "text-fg-tertiary"}`}>
                          {row.targetTitle ?? "—"}
                        </span>
                        <span className="flex justify-end">
                          <TrackStatusBadge status={row.status} />
                        </span>
                      </div>
                    ))}
                  </div>
                </div>

                {active.unmatchedTracks > 0 && (
                  <p className="mt-1.5 text-[11px] leading-relaxed text-fg-tertiary">
                    Несопоставленные треки источника ({pluralCount(active.unmatchedTracks, "трек", "трека", "треков")})
                    перенесутся в цель как бонус.
                  </p>
                )}
                {active.bonusTracks > 0 && (
                  <p className="mt-1.5 text-[11px] leading-relaxed text-fg-tertiary">
                    Бонус-треки: {pluralCount(active.bonusTracks, "трек", "трека", "треков")} есть только в цели и
                    останутся в ней.
                  </p>
                )}

                <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 rounded-base border border-border bg-bg px-3 py-2 text-[11px] text-fg-secondary">
                  <span className="inline-flex items-center gap-1.5">
                    <Disc3 size={13} className="text-primary" />
                    При включении удалится {pluralCount(removedReleaseCount(active), "релиз", "релиза", "релизов")}
                  </span>
                  <span>
                    перенесётся{" "}
                    <strong className="font-semibold text-fg">
                      {pluralCount(transferredListensOf(active), "прослушивание", "прослушивания", "прослушиваний")}
                    </strong>
                  </span>
                  <span>
                    отбросится{" "}
                    <strong className="font-semibold text-fg">
                      {pluralCount(droppedDuplicatesOf(active), "дубль", "дубля", "дублей")}
                    </strong>
                  </span>
                </div>
              </div>
            </div>

            <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-border bg-bg-secondary px-5 py-3.5">
              <div className="min-w-0 flex-1">
                <p role="status" className="text-sm font-medium leading-snug">
                  {summarySentence(summary)}
                </p>
                <p className={`mt-0.5 text-[11px] ${confirmed ? "text-success" : "text-fg-tertiary"}`}>
                  {confirmed
                    ? "Mock: подтверждение получено, ничего не сохранено."
                    : "Галочки меняются слева или в карточке кандидата — сводка пересчитывается сразу."}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <Button variant="default" onClick={onClose}>
                  Отмена
                </Button>
                <button
                  type="button"
                  onClick={() => setConfirmed(true)}
                  disabled={summary.selectedCount === 0}
                  className="rounded-base bg-primary px-5 py-2.5 text-sm font-medium text-bg transition-colors hover:bg-primary-dim disabled:cursor-not-allowed disabled:opacity-40"
                >
                  Слить выбранное
                </button>
              </div>
            </footer>
          </section>
        </div>
      </div>
    </div>,
    document.body,
  );
}
