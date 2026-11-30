import { useState } from "react";
import { Modal } from "./Modal";
import { AsyncButton } from "../AsyncButton";
import { createTrackRedirect } from "api/api";
import SubHeader from "../primitives/SubHeader";

interface Props {
  open: boolean;
  setOpen: Function;
  targetTrackId: number;
  targetTitle: string;
}

export default function RedirectModal({
  open,
  setOpen,
  targetTrackId,
  targetTitle,
}: Props) {
  const [sourceArtist, setSourceArtist] = useState("");
  const [sourceTitle, setSourceTitle] = useState("");
  const [sourceAlbum, setSourceAlbum] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const submit = () => {
    setError("");
    if (sourceTitle.trim() === "") {
      setError("source title is required");
      return;
    }
    setLoading(true);
    createTrackRedirect({
      source_artist: sourceArtist,
      source_title: sourceTitle,
      source_album: sourceAlbum,
      target_track_id: targetTrackId,
    })
      .then(() => {
        setLoading(false);
        setOpen(false);
        window.location.reload();
      })
      .catch((err) => {
        setLoading(false);
        setError(err.message || "failed to create redirect");
      });
  };

  return (
    <Modal isOpen={open} onClose={() => setOpen(false)}>
      <SubHeader>Redirect scrobbles to "{targetTitle}"</SubHeader>
      <p className="mb-4">
        Future scrobbles matching these values will be saved to this track.
      </p>
      <div className="flex flex-col gap-3">
        <input
          type="text"
          placeholder="Source artist (optional)"
          className="w-full fg bg rounded p-2"
          value={sourceArtist}
          onChange={(e) => setSourceArtist(e.target.value)}
        />
        <input
          type="text"
          placeholder="Source track title"
          className="w-full fg bg rounded p-2"
          value={sourceTitle}
          onChange={(e) => setSourceTitle(e.target.value)}
        />
        <input
          type="text"
          placeholder="Source album (optional)"
          className="w-full fg bg rounded p-2"
          value={sourceAlbum}
          onChange={(e) => setSourceAlbum(e.target.value)}
        />
        <AsyncButton loading={loading} onClick={submit}>
          Create Redirect
        </AsyncButton>
        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}
