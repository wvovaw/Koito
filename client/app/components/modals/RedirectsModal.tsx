import { useEffect, useState } from "react";
import {
  deleteTrackRedirect,
  getRedirects,
  setTrackRedirectEnabled,
  type TrackRedirect,
} from "api/api";
import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";
import { Link } from "react-router";

export default function RedirectsModal() {
  const [redirects, setRedirects] = useState<TrackRedirect[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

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

  const toggle = (redirect: TrackRedirect) => {
    setTrackRedirectEnabled(redirect.id, !redirect.enabled).then((r) => {
      if (r.ok) {
        setRedirects((prev) =>
          prev.map((item) =>
            item.id === redirect.id
              ? { ...item, enabled: !item.enabled }
              : item,
          ),
        );
      }
    });
  };

  const remove = (redirect: TrackRedirect) => {
    deleteTrackRedirect(redirect.id).then((r) => {
      if (r.ok) {
        setRedirects((prev) => prev.filter((item) => item.id !== redirect.id));
      }
    });
  };

  return (
    <div>
      <SubHeader>Scrobble Redirects</SubHeader>
      <p className="mb-4">
        Future scrobbles matching the source fields are saved to the target
        track.
      </p>
      {loading && <p>Loading...</p>}
      {error && <p className="error">{error}</p>}
      {!loading && redirects.length === 0 && (
        <p>No redirects yet. They are created when you merge a track with redirect enabled.</p>
      )}
      <div className="flex flex-col gap-2">
        {redirects.map((redirect) => (
          <div
            key={redirect.id}
            className="flex flex-col sm:flex-row sm:items-center gap-2 rounded-md border p-3"
          >
            <div className="flex-grow min-w-0">
              <div>
                <span className="text-(--color-fg-secondary)">
                  {redirect.source_artist || "any artist"}
                </span>
                {" — "}
                <strong>{redirect.source_title}</strong>
                {redirect.source_album && (
                  <span className="text-(--color-fg-tertiary)">
                    {" "}
                    ({redirect.source_album})
                  </span>
                )}
              </div>
              <div>→ <Link to={`/track/${redirect.target_track_id}`}>{redirect.target_title}</Link></div>
              <div className="text-(--color-fg-tertiary)">
                {redirect.origin}
                {!redirect.enabled && " — disabled"}
              </div>
            </div>
            <AsyncButton onClick={() => toggle(redirect)}>
              {redirect.enabled ? "Disable" : "Enable"}
            </AsyncButton>
            <AsyncButton danger confirm onClick={() => remove(redirect)}>
              Delete
            </AsyncButton>
          </div>
        ))}
      </div>
    </div>
  );
}
