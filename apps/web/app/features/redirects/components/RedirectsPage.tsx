import { useQuery } from "@tanstack/react-query";
import { ArrowLeftRight } from "lucide-react";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router";

import type { TrackRedirect } from "~/shared/api/client";

import { useAppContext } from "~/shared/providers/AppProvider";
import { Card } from "~/shared/ui/Card";

import { useDeleteRedirect, useToggleRedirect } from "../api/mutations";
import { redirectsQueryOptions } from "../api/queries";
import { filterRedirects, parseRedirectFilter, type RedirectFilter } from "../model/filters";
import RedirectCard from "./RedirectCard";

export function RedirectsPage() {
  const { user } = useAppContext();
  const location = useLocation();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [pendingDeleteId, setPendingDeleteId] = useState<number | null>(null);

  const currentParams = new URLSearchParams(location.search);
  const filter = parseRedirectFilter(currentParams.get("filter"));

  const setFilter = (nextFilter: RedirectFilter) => {
    const nextParams = new URLSearchParams(location.search);
    if (nextFilter === "all") {
      nextParams.delete("filter");
    } else {
      nextParams.set("filter", nextFilter);
    }
    const search = nextParams.toString();
    navigate(`${location.pathname}${search ? `?${search}` : ""}`, { replace: false });
  };

  const redirectsQuery = useQuery(redirectsQueryOptions);
  const redirects = redirectsQuery.data ?? [];
  const loading = redirectsQuery.isPending;
  const queryError = redirectsQuery.isError ? redirectsQuery.error.message || "failed to load redirects" : "";
  const displayError = error || queryError;

  const toggleMutation = useToggleRedirect();
  const deleteMutation = useDeleteRedirect();

  useEffect(() => {
    if (pendingDeleteId === null) return;
    const timeout = setTimeout(() => setPendingDeleteId(null), 3000);
    return () => clearTimeout(timeout);
  }, [pendingDeleteId]);

  const toggle = (redirect: TrackRedirect) => {
    setError("");
    toggleMutation.mutate(redirect, { onError: () => setError("failed to update redirect") });
  };

  const remove = (redirect: TrackRedirect) => {
    if (pendingDeleteId !== redirect.id) {
      setPendingDeleteId(redirect.id);
      return;
    }
    setPendingDeleteId(null);
    setError("");
    deleteMutation.mutate(redirect, { onError: () => setError("failed to delete redirect") });
  };

  const activeCount = redirects.filter((item) => item.enabled).length;
  const pausedCount = redirects.length - activeCount;
  const filtered = filterRedirects(redirects, filter);

  const filters: { key: RedirectFilter; label: string; count: number }[] = [
    { key: "all", label: "All", count: redirects.length },
    { key: "active", label: "Active", count: activeCount },
    { key: "paused", label: "Paused", count: pausedCount },
  ];

  return (
    <main className="w-full min-h-screen">
      <div className="mx-auto w-19/20 max-w-[1080px] pt-7 sm:pt-12 pb-16">
        <div className="mb-8 flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <div className="mb-2 flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-bg-tertiary text-primary">
                <ArrowLeftRight size={20} />
              </div>
              <h1>Redirects</h1>
            </div>
            <p className="max-w-2xl text-fg-secondary">
              Incoming scrobbles that match a source are saved to the target track instead. Disable a rule to pause it
              without deleting it.
            </p>
          </div>
          <div className="flex items-center gap-2 text-sm text-fg-tertiary">
            <span className="h-2 w-2 rounded-full bg-success" />
            {activeCount} active {activeCount === 1 ? "rule" : "rules"}
          </div>
        </div>

        {!user && (
          <Card className="mb-5 p-4 text-sm text-fg-secondary">
            Read-only view. Log in from Settings → Account to edit redirects.
          </Card>
        )}

        {!loading && !displayError && redirects.length > 0 && (
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div className="inline-flex items-center gap-1 rounded-lg border border-border bg-bg-secondary p-1">
              {filters.map((item) => (
                <button
                  key={item.key}
                  onClick={() => setFilter(item.key)}
                  aria-pressed={filter === item.key}
                  className={`rounded-md px-3 py-1.5 text-sm transition-colors ${
                    filter === item.key ? "bg-bg-tertiary text-fg" : "text-fg-secondary hover:text-fg"
                  }`}
                >
                  {item.label}
                  <span className="ml-1.5 text-xs text-fg-tertiary">{item.count}</span>
                </button>
              ))}
            </div>
            <span className="text-xs text-fg-tertiary">
              Showing {filtered.length} of {redirects.length}
            </span>
          </div>
        )}

        {loading && (
          <div className="flex flex-col gap-3">
            {[0, 1, 2].map((i) => (
              <Card key={i} className="h-[132px] animate-pulse opacity-70" />
            ))}
          </div>
        )}

        {!loading && displayError && (
          <Card className="p-5">
            <p className="text-error">{displayError}</p>
          </Card>
        )}

        {!loading && !displayError && redirects.length === 0 && (
          <Card className="flex flex-col items-center px-6 py-14 text-center">
            <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-bg-tertiary text-fg-tertiary">
              <ArrowLeftRight size={24} />
            </div>
            <h3 className="mb-2">No redirects yet</h3>
            <p className="max-w-md text-sm text-fg-secondary">
              Merge a track with “Redirect future scrobbles” enabled and the old title will start routing to the kept
              track.
            </p>
          </Card>
        )}

        {!loading && !displayError && redirects.length > 0 && filtered.length === 0 && (
          <Card className="p-6 text-center text-sm text-fg-secondary">
            No {filter === "active" ? "active" : "paused"} redirects.
          </Card>
        )}

        <div className="flex flex-col gap-3">
          {filtered.map((redirect) => {
            const isBusy =
              (toggleMutation.isPending && toggleMutation.variables?.id === redirect.id) ||
              (deleteMutation.isPending && deleteMutation.variables?.id === redirect.id);
            return (
              <RedirectCard
                key={redirect.id}
                redirect={redirect}
                canEdit={Boolean(user)}
                isBusy={isBusy}
                confirmingDelete={pendingDeleteId === redirect.id}
                onToggle={toggle}
                onDelete={remove}
              />
            );
          })}
        </div>
      </div>
    </main>
  );
}
