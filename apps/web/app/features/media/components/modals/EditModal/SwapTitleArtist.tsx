import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeftRight } from "lucide-react";
import { useState } from "react";

import { swapTrackTitleArtist } from "~/shared/api/operations";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

import { trackQueryOptions } from "../../../api/queries";

interface Props {
  id: number;
}

const normalize = (value: string) => value.trim().toLowerCase().replace(/\s+/g, " ");

export default function SwapTitleArtist({ id }: Props) {
  const [confirming, setConfirming] = useState(false);
  const [clearMbid, setClearMbid] = useState(true);
  const [error, setError] = useState<string>();
  const [success, setSuccess] = useState<string>();
  const queryClient = useQueryClient();
  const { isPending, isError, data: track, error: queryError } = useQuery(trackQueryOptions(id));

  const mutation = useMutation({
    mutationFn: (shouldClearMbid: boolean) => swapTrackTitleArtist(id, { clearMbid: shouldClearMbid }),
    onMutate: () => {
      setError(undefined);
      setSuccess(undefined);
    },
    onSuccess: async () => {
      setConfirming(false);
      setSuccess("Title and artist swapped.");
      await queryClient.invalidateQueries();
    },
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const header = <SubHeader>Swap Title and Artist</SubHeader>;

  if (isPending) {
    return (
      <div className="w-full">
        {header}
        <p>Loading...</p>
      </div>
    );
  }

  if (isError) {
    return (
      <div className="w-full">
        {header}
        <p className="text-error">Error: {queryError.message}</p>
      </div>
    );
  }

  const primaryArtist = track?.artists[0];
  if (!track || !primaryArtist) {
    return (
      <div className="w-full">
        {header}
        <p>This track has no primary artist to swap.</p>
      </div>
    );
  }

  const multipleArtists = track.artists.length > 1;
  const sameTitleAndArtist = normalize(track.title) === normalize(primaryArtist.name);

  const startConfirm = () => {
    setError(undefined);
    setSuccess(undefined);
    setConfirming(true);
  };

  return (
    <div className="w-full">
      {header}
      <div className="flex flex-col gap-4">
        <p className="text-fg-secondary">
          Swap the track title and primary artist in place. Listens stay on this track, and future scrobbles of the old
          pair redirect here.
        </p>
        <div className="flex flex-wrap items-center gap-2 rounded-md bg-bg p-3">
          <span>
            <strong>{track.title}</strong> by <strong>{primaryArtist.name}</strong>
          </span>
          <ArrowLeftRight size={16} className="text-fg-secondary" />
          <span>
            <strong>{primaryArtist.name}</strong> by <strong>{track.title}</strong>
          </span>
        </div>
        {multipleArtists && (
          <p className="text-warning">
            This track has multiple artists. Only the primary artist will be swapped; other artists will stay attached
            as non-primary.
          </p>
        )}
        {sameTitleAndArtist && <p className="text-warning">Track title and primary artist are the same.</p>}
        {!confirming ? (
          <div>
            <AsyncButton loading={mutation.isPending} disabled={sameTitleAndArtist} onClick={startConfirm}>
              Swap title and artist
            </AsyncButton>
          </div>
        ) : (
          <div className="flex flex-col gap-3 rounded-md border border-border p-4">
            <p>
              Confirm: <strong>{track.title}</strong> by <strong>{primaryArtist.name}</strong> becomes{" "}
              <strong>{primaryArtist.name}</strong> by <strong>{track.title}</strong>.
            </p>
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={clearMbid} onChange={(event) => setClearMbid(event.target.checked)} />
              Clear the track MusicBrainz ID
            </label>
            <div className="flex gap-2">
              <AsyncButton loading={mutation.isPending} onClick={() => mutation.mutate(clearMbid)}>
                Confirm swap
              </AsyncButton>
              <AsyncButton loading={mutation.isPending} onClick={() => setConfirming(false)}>
                Cancel
              </AsyncButton>
            </div>
          </div>
        )}
        {error && <p className="text-error">{error}</p>}
        {success && <p className="text-success">{success}</p>}
      </div>
    </div>
  );
}
