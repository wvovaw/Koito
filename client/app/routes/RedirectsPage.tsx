import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router";
import {
  ArrowLeftRight,
  ArrowRight,
  CalendarDays,
  GitMerge,
  Trash2,
} from "lucide-react";
import Image from "~/components/primitives/Image";
import {
  deleteTrackRedirect,
  getRedirects,
  imageUrl,
  setTrackRedirectEnabled,
  type TrackRedirect,
} from "api/api";
import { useAppContext } from "~/providers/AppProvider";

type Filter = "all" | "active" | "paused";

const formatDate = (value: string) =>
  new Intl.DateTimeFormat(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  }).format(new Date(value));

export default function RedirectsPage() {
  const { user } = useAppContext();
  const [redirects, setRedirects] = useState<TrackRedirect[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [busyIds, setBusyIds] = useState<Set<number>>(() => new Set());
  const [pendingDeleteId, setPendingDeleteId] = useState<number | null>(null);

  useEffect(() => {
    getRedirects()
      .then((r) => {
        setRedirects(r ?? []);
        setLoading(false);
      })
      .catch((err) => {
        setError(err.message || "failed to load redirects");
        setLoading(false);
      });
  }, []);

  useEffect(() => {
    if (pendingDeleteId === null) return;
    const timeout = setTimeout(() => setPendingDeleteId(null), 3000);
    return () => clearTimeout(timeout);
  }, [pendingDeleteId]);

  const setBusy = (id: number, busy: boolean) => {
    setBusyIds((prev) => {
      const next = new Set(prev);
      if (busy) next.add(id);
      else next.delete(id);
      return next;
    });
  };

  const toggle = async (redirect: TrackRedirect) => {
    setBusy(redirect.id, true);
    try {
      const r = await setTrackRedirectEnabled(redirect.id, !redirect.enabled);
      if (!r.ok) {
        setError("failed to update redirect");
        return;
      }
      setRedirects((prev) =>
        prev.map((item) =>
          item.id === redirect.id
            ? { ...item, enabled: !item.enabled }
            : item,
        ),
      );
    } catch {
      setError("failed to update redirect");
    } finally {
      setBusy(redirect.id, false);
    }
  };

  const remove = async (redirect: TrackRedirect) => {
    if (pendingDeleteId !== redirect.id) {
      setPendingDeleteId(redirect.id);
      return;
    }
    setPendingDeleteId(null);
    setBusy(redirect.id, true);
    try {
      const r = await deleteTrackRedirect(redirect.id);
      if (!r.ok) {
        setError("failed to delete redirect");
        return;
      }
      setRedirects((prev) => prev.filter((item) => item.id !== redirect.id));
    } catch {
      setError("failed to delete redirect");
    } finally {
      setBusy(redirect.id, false);
    }
  };

  const activeCount = useMemo(
    () => redirects.filter((item) => item.enabled).length,
    [redirects],
  );
  const pausedCount = redirects.length - activeCount;

  const filtered = useMemo(() => {
    if (filter === "active") return redirects.filter((item) => item.enabled);
    if (filter === "paused") return redirects.filter((item) => !item.enabled);
    return redirects;
  }, [redirects, filter]);

  const filters: { key: Filter; label: string; count: number }[] = [
    { key: "all", label: "All", count: redirects.length },
    { key: "active", label: "Active", count: activeCount },
    { key: "paused", label: "Paused", count: pausedCount },
  ];

  return (
    <main className="w-full min-h-screen">
      <title>Redirects - Koito</title>
      <meta property="og:title" content="Redirects - Koito" />
      <meta property="description" content="Scrobble redirect rules in Koito" />
      <div className="mx-auto w-19/20 max-w-[1080px] pt-7 sm:pt-12 pb-16">
        <div className="mb-8 flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <div className="mb-2 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-(--color-bg-tertiary) text-(--color-primary)">
                <ArrowLeftRight size={20} />
              </div>
              <h1>Redirects</h1>
            </div>
            <p className="max-w-2xl text-(--color-fg-secondary)">
              Incoming scrobbles that match a source are saved to the target
              track instead. Disable a rule to pause it without deleting it.
            </p>
          </div>
          <div className="flex items-center gap-2 text-sm text-(--color-fg-tertiary)">
            <span className="h-2 w-2 rounded-full bg-(--color-success)" />
            {activeCount} active {activeCount === 1 ? "rule" : "rules"}
          </div>
        </div>

        {!loading && !error && redirects.length > 0 && (
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div className="inline-flex items-center gap-1 rounded-lg border border-(--color-bg-tertiary) bg-(--color-bg-secondary) p-1">
              {filters.map((item) => (
                <button
                  key={item.key}
                  onClick={() => setFilter(item.key)}
                  className={`rounded-md px-3 py-1.5 text-sm transition-colors ${
                    filter === item.key
                      ? "bg-(--color-bg-tertiary) text-(--color-fg)"
                      : "text-(--color-fg-secondary) hover:text-(--color-fg)"
                  }`}
                >
                  {item.label}
                  <span className="ml-1.5 text-xs text-(--color-fg-tertiary)">
                    {item.count}
                  </span>
                </button>
              ))}
            </div>
            <span className="text-xs text-(--color-fg-tertiary)">
              Showing {filtered.length} of {redirects.length}
            </span>
          </div>
        )}

        {loading && (
          <div className="flex flex-col gap-3">
            {[0, 1, 2].map((i) => (
              <div
                key={i}
                className="card h-[132px] animate-pulse opacity-70"
              />
            ))}
          </div>
        )}

        {!loading && error && (
          <div className="card p-5">
            <p className="error">{error}</p>
          </div>
        )}

        {!loading && !error && redirects.length === 0 && (
          <div className="card flex flex-col items-center px-6 py-14 text-center">
            <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-(--color-bg-tertiary) text-(--color-fg-tertiary)">
              <ArrowLeftRight size={24} />
            </div>
            <h3 className="mb-2">No redirects yet</h3>
            <p className="max-w-md text-sm text-(--color-fg-secondary)">
              Merge a track with “Redirect future scrobbles” enabled and the
              old title will start routing to the kept track.
            </p>
          </div>
        )}

        {!loading && !error && redirects.length > 0 && filtered.length === 0 && (
          <div className="card p-6 text-center text-sm text-(--color-fg-secondary)">
            No {filter === "active" ? "active" : "paused"} redirects.
          </div>
        )}

        <div className="flex flex-col gap-3">
          {filtered.map((redirect) => {
            const isBusy = busyIds.has(redirect.id);
            const confirmingDelete = pendingDeleteId === redirect.id;
            const merged = redirect.origin === "merge";
            return (
              <article
                key={redirect.id}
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
                            merged
                              ? "bg-(--color-info)/15 text-(--color-info)"
                              : "bg-(--color-accent)/15 text-(--color-accent)"
                          }`}
                        >
                          {merged && <GitMerge size={11} />}
                          {merged ? "From merge" : "Manual rule"}
                        </span>
                      </div>
                      <div className="truncate text-sm text-(--color-fg-secondary)">
                        {redirect.source_artist || "Any artist"}
                      </div>
                      <div className="truncate text-[17px] font-medium">
                        {redirect.source_title}
                      </div>
                      {redirect.source_album && (
                        <div className="mt-0.5 truncate text-xs text-(--color-fg-tertiary)">
                          Album: {redirect.source_album}
                        </div>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center justify-center">
                      <div className="flex h-9 w-9 items-center justify-center rounded-full border border-(--color-bg-tertiary) bg-(--color-bg) text-(--color-primary)">
                        <ArrowRight
                          size={16}
                          className="rotate-90 sm:rotate-0"
                        />
                      </div>
                    </div>

                    <div className="flex min-w-0 flex-1 items-center gap-3">
                      <Link
                        to={`/track/${redirect.target_track_id}`}
                        className="shrink-0"
                      >
                        <Image
                          src={
                            redirect.target_image?.small ??
                            imageUrl("", "small")
                          }
                          size={56}
                          alt={redirect.target_title}
                          lazy
                        />
                      </Link>
                      <div className="min-w-0">
                        <div className="mb-1 text-[11px] uppercase tracking-[0.12em] text-(--color-fg-tertiary)">
                          Saved as
                        </div>
                        {redirect.target_artist && (
                          <div className="truncate text-sm text-(--color-fg-secondary)">
                            {redirect.target_artist}
                          </div>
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

                  {user && (
                    <div className="flex items-center justify-between gap-3 border-t border-(--color-bg-tertiary) pt-3 lg:justify-end lg:border-t-0 lg:pt-0 lg:pl-3">
                      <div className="flex items-center gap-2">
                        <span
                          className={`text-xs font-medium ${
                            redirect.enabled
                              ? "text-(--color-success)"
                              : "text-(--color-fg-tertiary)"
                          }`}
                        >
                          {redirect.enabled ? "Active" : "Paused"}
                        </span>
                        <button
                          type="button"
                          role="switch"
                          aria-checked={redirect.enabled}
                          aria-label={
                            redirect.enabled
                              ? "Pause redirect"
                              : "Enable redirect"
                          }
                          disabled={isBusy}
                          onClick={() => toggle(redirect)}
                          className={`relative h-6 w-11 shrink-0 rounded-full transition-colors disabled:opacity-50 ${
                            redirect.enabled
                              ? "bg-(--color-primary)"
                              : "bg-(--color-bg-tertiary)"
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
                        onClick={() => remove(redirect)}
                        aria-label={
                          confirmingDelete
                            ? "Confirm delete redirect"
                            : "Delete redirect"
                        }
                        title={
                          confirmingDelete
                            ? "Click again to delete"
                            : "Delete redirect"
                        }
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
                  <span>
                    {merged
                      ? "Created when the duplicate track was merged"
                      : "Created as a manual redirect"}
                  </span>
                </div>
              </article>
            );
          })}
        </div>
      </div>
    </main>
  );
}
