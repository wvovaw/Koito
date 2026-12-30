import { AlertTriangle, ArrowRight, ChevronDown, ChevronUp, Disc3 } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "~/shared/ui/Button";
import { Modal } from "~/shared/ui/Modal";

import type { DedupCandidate, PrototypeScenario } from "./prototypeData";

import { getScenarioCandidates, getScenarioInfo, WARNING_KIND_LABEL, type DedupWarning } from "./prototypeData";
import { LevelBadge, MockCover, MockTag, TrackStatusBadge } from "./PrototypeShared";
import {
  defaultSelectedIds,
  droppedDuplicatesOf,
  pluralCount,
  removedReleaseCount,
  shortMbid,
  summarize,
  summarySentence,
  totalListensOf,
  transferredListensOf,
} from "./prototypeUtils";

interface Props {
  scenario: PrototypeScenario;
  onClose: () => void;
}

function uniqueWarningLabels(warnings: DedupWarning[]): string[] {
  return [...new Set(warnings.map((warning) => WARNING_KIND_LABEL[warning.kind]))];
}

function CandidateDetail({ candidate }: { candidate: DedupCandidate }) {
  return (
    <div className="border-t border-border bg-bg-secondary/45 px-4 py-4">
      {candidate.edges.length > 1 && (
        <div className="mb-3 rounded-base border border-border bg-bg px-3 py-2">
          <p className="mb-1.5 text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">Пары в группе</p>
          <div className="flex flex-col gap-1.5">
            {candidate.edges.map((edge) => (
              <div key={`${edge.fromId}-${edge.toId}`} className="flex flex-wrap items-center gap-2 text-[11px]">
                <span className="font-mono text-fg-tertiary">
                  #{edge.fromId} ↔ #{edge.toId}
                </span>
                <LevelBadge level={edge.level} confidence={edge.confidence} className="px-1.5 py-0 text-[10px]" />
                <span className="text-fg-secondary">{edge.note}</span>
              </div>
            ))}
          </div>
        </div>
      )}

      {candidate.warnings.length > 0 && (
        <div className="mb-4 flex flex-col gap-2">
          {candidate.warnings.map((warning) => (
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

      <div className="mb-4">
        <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">Релизы</p>
        <div className={`grid gap-2.5 ${candidate.releases.length > 2 ? "lg:grid-cols-3" : "sm:grid-cols-2"}`}>
          {candidate.releases.map((release) => {
            const isSurvivor = release.id === candidate.survivorId;
            const transferred = Math.max(0, release.listens - release.conflicts);
            return (
              <div
                key={release.id}
                className={`flex flex-col rounded-base border p-3 ${
                  isSurvivor ? "border-success/45 bg-success/[0.05]" : "border-border bg-bg"
                }`}
              >
                <div className="flex items-start gap-2.5">
                  <MockCover cover={release.cover} alt={release.title} size={48} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-start justify-between gap-2">
                      <p className="text-sm font-medium leading-snug">{release.title}</p>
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
                      {release.artist} · #{release.id}
                    </p>
                  </div>
                </div>
                <div className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 text-[11px] text-fg-secondary">
                  <span>
                    Треков:{" "}
                    <strong className="font-medium text-fg">
                      {release.uniqueTrackCount
                        ? `${release.uniqueTrackCount} уник. / ${release.trackCount} записей`
                        : release.trackCount}
                    </strong>
                  </span>
                  <span>
                    Прослушиваний: <strong className="font-medium text-fg">{release.listens}</strong>
                  </span>
                  <span className="col-span-2">
                    MBID: <span className="font-mono text-fg-secondary">{shortMbid(release.mbid)}</span>
                  </span>
                </div>
                <div
                  className={`mt-2 border-t pt-2 text-[11px] ${
                    isSurvivor ? "border-success/20 text-success" : "border-border text-fg-secondary"
                  }`}
                >
                  {isSurvivor
                    ? "Цель: треки и прослушивания останутся здесь"
                    : `Перенесётся ${pluralCount(transferred, "прослушивание", "прослушивания", "прослушиваний")} · отбросится ${pluralCount(release.conflicts, "дубль", "дубля", "дублей")}`}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      <div>
        <div className="mb-2 flex flex-wrap items-end justify-between gap-2">
          <p className="text-[11px] font-semibold uppercase tracking-wider text-fg-tertiary">Треки</p>
          <div className="flex flex-wrap gap-1.5 text-[11px]">
            <span className="rounded-full border border-success/40 bg-success/10 px-2 py-0.5 text-success">
              Сопоставлено {candidate.matchedTracks}
            </span>
            <span className="rounded-full border border-warning/40 bg-warning/10 px-2 py-0.5 text-warning">
              Не сопоставлено {candidate.unmatchedTracks}
            </span>
            <span className="rounded-full border border-info/40 bg-info/10 px-2 py-0.5 text-info">
              Бонус в цели {candidate.bonusTracks}
            </span>
            {candidate.duplicateEntries > 0 && (
              <span className="rounded-full border border-warning/40 bg-warning/10 px-2 py-0.5 text-warning">
                Дублей в источнике {candidate.duplicateEntries}
              </span>
            )}
          </div>
        </div>
        <div className="max-h-40 overflow-y-auto rounded-base border border-border bg-bg">
          {candidate.trackRows.map((row) => (
            <div
              key={row.key}
              className="flex items-center gap-2 border-b border-border/60 px-2.5 py-1.5 text-[11px] last:border-b-0"
            >
              <span className="w-11 shrink-0 font-mono text-[10px] text-fg-tertiary">#{row.releaseId}</span>
              <span
                className="min-w-0 flex-1 truncate text-fg-secondary"
                title={row.note ? `${row.title} — ${row.note}` : row.title}
              >
                {row.title}
              </span>
              <ArrowRight size={12} className="shrink-0 text-fg-tertiary" />
              <span
                className={`min-w-0 flex-1 truncate ${row.targetTitle ? "text-fg" : "text-fg-tertiary"}`}
                title={row.targetTitle ?? "—"}
              >
                {row.targetTitle ?? "—"}
              </span>
              <TrackStatusBadge status={row.status} />
            </div>
          ))}
        </div>
        {candidate.unmatchedTracks > 0 && (
          <p className="mt-1 text-[11px] leading-relaxed text-fg-tertiary">
            Несопоставленные треки источника ({pluralCount(candidate.unmatchedTracks, "трек", "трека", "треков")})
            перенесутся в цель как бонус.
          </p>
        )}
        {candidate.bonusTracks > 0 && (
          <p className="mt-1 text-[11px] leading-relaxed text-fg-tertiary">
            Бонус-треки: {pluralCount(candidate.bonusTracks, "трек", "трека", "треков")} есть только в цели и останутся
            в ней.
          </p>
        )}
        <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-fg-secondary">
          <span className="inline-flex items-center gap-1">
            <Disc3 size={13} className="text-primary" />
            Удалится {pluralCount(removedReleaseCount(candidate), "релиз", "релиза", "релизов")}
          </span>
          <span>
            Перенесётся{" "}
            <strong className="font-semibold text-fg">
              {pluralCount(transferredListensOf(candidate), "прослушивание", "прослушивания", "прослушиваний")}
            </strong>
          </span>
          <span>
            Отбросится{" "}
            <strong className="font-semibold text-fg">
              {pluralCount(droppedDuplicatesOf(candidate), "дубль", "дубля", "дублей")}
            </strong>
          </span>
        </div>
      </div>
    </div>
  );
}

export function VariantA({ scenario, onClose }: Props) {
  const info = getScenarioInfo(scenario);
  const candidates = getScenarioCandidates(scenario);
  const baseId = useId();
  const [selected, setSelected] = useState<Set<string>>(() => defaultSelectedIds(candidates));
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set([candidates[0].id]));
  const [confirmed, setConfirmed] = useState(false);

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

  const toggleExpanded = (id: string) => {
    setExpanded((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const resetSelection = () => {
    setSelected(defaultSelectedIds(candidates));
    setConfirmed(false);
  };

  return (
    <Modal isOpen onClose={onClose} maxW={1040} align="top" ariaLabel="Предпросмотр дублей релизов">
      <div className="flex max-h-[calc(80vh-8rem)] flex-col">
        <header className="shrink-0 border-b border-border pb-4 pr-8">
          <div className="flex flex-wrap items-center gap-2">
            <MockTag />
            <span className="text-[11px] text-fg-tertiary">mock-данные · ничего не сохраняется</span>
          </div>
          <h2 className="mt-2 font-display text-2xl font-semibold leading-tight">{info.modalTitle}</h2>
          <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-fg-secondary">
            <span className="font-medium text-fg">{info.from.title}</span>
            <span className="text-fg-tertiary">{info.from.meta}</span>
            <ArrowRight size={13} className="shrink-0 text-primary" />
            <span className="font-medium text-primary">{info.to.title}</span>
            <span className="text-fg-tertiary">{info.to.meta}</span>
          </div>
        </header>

        <div className="mt-4 flex shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 text-[11px] text-fg-tertiary">
          <span>
            Дубли релизов · {pluralCount(candidates.length, "кандидат", "кандидата", "кандидатов")} · выбрано{" "}
            {selected.size} из {candidates.length}
          </span>
          <span>A/B отмечены заранее, кроме конфликтов MBID и состава артистов; C/D — вручную</span>
        </div>

        <div className="mt-2 min-h-0 flex-1 overflow-y-auto rounded-base border border-border bg-bg">
          <div className="divide-y divide-border">
            {candidates.map((candidate) => {
              const isSelected = selected.has(candidate.id);
              const isExpanded = expanded.has(candidate.id);
              const panelId = `${baseId}-panel-${candidate.id}`;
              const warningLabels = uniqueWarningLabels(candidate.warnings);
              const hasBlockingWarning = candidate.warnings.some((warning) => warning.blocksAutoSelect);
              const releaseIds = candidate.releases.map((release) => `#${release.id}`).join(" · ");
              return (
                <div key={candidate.id} className={isSelected ? "bg-primary/[0.035]" : undefined}>
                  <div className="flex items-start gap-3 px-4 py-3">
                    <input
                      type="checkbox"
                      checked={isSelected}
                      onChange={() => toggleSelected(candidate.id)}
                      aria-label={`Слить: ${candidate.title}`}
                      className="mt-1 shrink-0"
                    />
                    <button
                      type="button"
                      onClick={() => toggleExpanded(candidate.id)}
                      aria-expanded={isExpanded}
                      aria-controls={panelId}
                      className="flex min-w-0 flex-1 items-start gap-3 text-left"
                    >
                      <LevelBadge level={candidate.level} confidence={candidate.confidence} className="mt-0.5" />
                      <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                          <span className="font-medium leading-snug">{candidate.title}</span>
                          {!isSelected && hasBlockingWarning && (
                            <span className="rounded-full border border-warning/40 bg-warning/10 px-1.5 py-0.5 text-[10px] font-medium leading-none text-warning">
                              не выбрано автоматически
                            </span>
                          )}
                        </span>
                        <span className="mt-0.5 block text-xs leading-relaxed text-fg-secondary">
                          {candidate.reason}
                        </span>
                        <span className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-fg-tertiary">
                          <span>{releaseIds}</span>
                          <span>·</span>
                          <span>{pluralCount(candidate.releases.length, "релиз", "релиза", "релизов")}</span>
                          <span>·</span>
                          <span>
                            {pluralCount(totalListensOf(candidate), "прослушивание", "прослушивания", "прослушиваний")}
                          </span>
                          {warningLabels.map((label) => (
                            <span
                              key={label}
                              className="inline-flex items-center gap-1 rounded-full border border-warning/35 bg-warning/10 px-1.5 py-0.5 text-[10px] leading-none text-warning"
                            >
                              <AlertTriangle size={10} />
                              {label}
                            </span>
                          ))}
                        </span>
                      </span>
                      <span className="mt-1 shrink-0 text-fg-tertiary">
                        {isExpanded ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
                      </span>
                    </button>
                  </div>
                  {isExpanded && (
                    <div id={panelId}>
                      <CandidateDetail candidate={candidate} />
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>

        <footer className="mt-4 shrink-0 border-t border-border pt-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0 flex-1">
              <p role="status" className="text-sm font-medium leading-relaxed">
                {summarySentence(summary)}
              </p>
              <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-fg-tertiary">
                <span>
                  Выбрано {selected.size} из {candidates.length}
                </span>
                {confirmed && (
                  <span role="status" className="text-success">
                    Mock: подтверждение получено, ничего не сохранено.
                  </span>
                )}
              </div>
            </div>
            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">
              <button
                type="button"
                onClick={resetSelection}
                className="px-2 py-1 text-xs text-fg-secondary underline-offset-2 hover:text-fg hover:underline"
              >
                Сбросить
              </button>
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
          </div>
        </footer>
      </div>
    </Modal>
  );
}
