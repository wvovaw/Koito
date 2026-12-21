import type { MergeSearchCleanerFunc } from "~/routes/MediaItems/MediaLayout";

import { mergeTracks } from "~/shared/api/operations";

import MergeModal from "./MergeModal";

const cleanTrackMergeResults: MergeSearchCleanerFunc = (r, id) => {
  r.albums = [];
  r.artists = [];
  r.tracks = r.tracks.filter((track) => track.id !== id);
  return r;
};

interface Props {
  track: { id: number; title: string };
  onClose: () => void;
}

export default function TrackMergeModal({ track, onClose }: Props) {
  return (
    <MergeModal
      open={true}
      setOpen={(open: boolean) => {
        if (!open) onClose();
      }}
      type="Track"
      currentId={track.id}
      currentTitle={track.title}
      mergeFunc={mergeTracks}
      mergeCleanerFunc={cleanTrackMergeResults}
    />
  );
}
