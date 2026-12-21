import { ArrowRight, CalendarDays, GitMerge, Trash2 } from "lucide-react";
import { Link } from "react-router";

import type { TrackRedirect } from "~/shared/api/client";

import Image from "~/shared/ui/Image";

interface RedirectCardProps {
  redirect: TrackRedirect;
  canEdit: boolean;
  isBusy: boolean;
  confirmingDelete: boolean;
  onToggle: (redirect: TrackRedirect) => void;
  onDelete: (redirect: TrackRedirect) => void;
}

const formatDate = (value: string) =>
  new Intl.DateTimeFormat(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  }).format(new Date(value));

const imageUrl = (id: string, size: string) => `/image/${size}/${id || "default"}`;

export default function RedirectCard({
  redirect,
  canEdit,
  isBusy,
  confirmingDelete,
  onToggle,
  onDelete,
}: RedirectCardProps) {
  const merged = redirect.origin === "merge";

  return (
    <article
      className={`rounded-xl border border-(--color-bg-tertiary) bg-(--color-bg-secondary) p-4 transition-all sm:p-5 ${
        redirect.enabled ? "" : "opacity-70"
      }`}
    >
      <div className="flex flex-col gap-4 lg:flex-row lg:items-center">
        <div className="flex min-w-0 flex-1 flex-col gap-3 sm:flex-row sm:items-center sm:gap-4">
          <div className="min-w-0 flex-1">
            <div className="mb-1.5 flex flex-wrap items-center gap-2 text-[11px] uppercase tracking-[0.12em] text-(--color-fg-tertiary)">
              <span>Scrobble received</span>
              <span
                className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium normal-case tracking-normal ${
                  merged ? "bg-(--color-info)/15 text-(--color-info)" : "bg-(--color-accent)/15 text-(--color-accent)"
                }`}
              >
                {merged && <GitMerge size={11} />}
                {merged ? "From merge" : "Manual rule"}
              </span>
            </div>
            <div className="truncate text-sm text-(--color-fg-secondary)">{redirect.source_artist || "Any artist"}</div>
            <div className="truncate text-[17px] font-medium">{redirect.source_title}</div>
            {redirect.source_album && (
              <div className="mt-0.5 truncate text-xs text-(--color-fg-tertiary)">Album: {redirect.source_album}</div>
            )}
          </div>

          <div className="flex shrink-0 items-center justify-center">
            <div className="flex h-9 w-9 items-center justify-center rounded-full border border-(--color-bg-tertiary) bg-(--color-bg) text-(--color-primary)">
              <ArrowRight size={16} className="rotate-90 sm:rotate-0" />
            </div>
          </div>

          <div className="flex min-w-0 flex-1 items-center gap-3">
            <Link to={`/track/${redirect.target_track_id}`} className="shrink-0">
              <Image
                src={redirect.target_image?.small ?? imageUrl("", "small")}
                size={56}
                alt={redirect.target_title}
                lazy
              />
            </Link>
            <div className="min-w-0">
              <div className="mb-1 text-[11px] uppercase tracking-[0.12em] text-(--color-fg-tertiary)">Saved as</div>
              {redirect.target_artist && (
                <div className="truncate text-sm text-(--color-fg-secondary)">{redirect.target_artist}</div>
              )}
              <Link
                to={`/track/${redirect.target_track_id}`}
                className="block truncate text-[17px] font-medium hover:text-(--color-fg-secondary)"
              >
                {redirect.target_title}
              </Link>
            </div>
          </div>
        </div>

        {canEdit && (
          <div className="flex items-center justify-between gap-3 border-t border-(--color-bg-tertiary) pt-3 lg:justify-end lg:border-t-0 lg:pt-0 lg:pl-3">
            <div className="flex items-center gap-2">
              <span
                className={`text-xs font-medium ${
                  redirect.enabled ? "text-(--color-success)" : "text-(--color-fg-tertiary)"
                }`}
              >
                {redirect.enabled ? "Active" : "Paused"}
              </span>
              <button
                type="button"
                role="switch"
                aria-checked={redirect.enabled}
                aria-label={redirect.enabled ? "Pause redirect" : "Enable redirect"}
                disabled={isBusy}
                onClick={() => onToggle(redirect)}
                className={`relative h-6 w-11 shrink-0 rounded-full transition-colors disabled:opacity-50 ${
                  redirect.enabled ? "bg-(--color-primary)" : "bg-(--color-bg-tertiary)"
                }`}
              >
                <span
                  className={`absolute top-0.5 left-0.5 h-5 w-5 rounded-full bg-(--color-bg) shadow transition-transform ${
                    redirect.enabled ? "translate-x-5" : ""
                  }`}
                />
              </button>
            </div>
            <button
              type="button"
              disabled={isBusy}
              onClick={() => onDelete(redirect)}
              aria-label={confirmingDelete ? "Confirm delete redirect" : "Delete redirect"}
              title={confirmingDelete ? "Click again to delete" : "Delete redirect"}
              className={`flex h-9 items-center justify-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors disabled:opacity-50 ${
                confirmingDelete
                  ? "border-(--color-error) bg-(--color-error) text-(--color-bg)"
                  : "border-(--color-bg-tertiary) text-(--color-fg-tertiary) hover:border-(--color-error) hover:text-(--color-error)"
              }`}
            >
              <Trash2 size={15} />
              {confirmingDelete && <span>Confirm</span>}
            </button>
          </div>
        )}
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-(--color-bg-tertiary) pt-3 text-xs text-(--color-fg-tertiary)">
        <span className="inline-flex items-center gap-1.5">
          <CalendarDays size={13} />
          Created {formatDate(redirect.created_at)}
        </span>
        <span>{merged ? "Created when the duplicate track was merged" : "Created as a manual redirect"}</span>
      </div>
    </article>
  );
}
