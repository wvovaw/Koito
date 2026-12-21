import MergeModal from "~/features/media/components/modals/MergeModal";
import { cleanTrackMergeResults } from "~/features/media/model/selectors";
import { mergeTracks } from "~/shared/api/operations";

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
