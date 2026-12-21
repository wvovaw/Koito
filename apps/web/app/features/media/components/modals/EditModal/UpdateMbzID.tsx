import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { updateMusicBrainzId } from "~/shared/api/operations";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

interface Props {
  type: string;
  id: number;
}

export default function UpdateMbzID({ type, id }: Props) {
  const [err, setError] = useState<string | undefined>();
  const [input, setInput] = useState("");
  const [success, setSuccess] = useState("");
  const queryClient = useQueryClient();

  const updateMutation = useMutation({
    mutationFn: (mbid: string) => updateMusicBrainzId(type, id, mbid),
    onSuccess: async () => {
      setSuccess("successfully updated MusicBrainz ID");
      await queryClient.invalidateQueries();
    },
    onError: (error) => setError(error instanceof Error ? error.message : String(error)),
  });

  const handleUpdateMbzID = () => {
    setError(undefined);
    if (input === "") {
      setError("no input");
      return;
    }
    updateMutation.mutate(input);
  };

  return (
    <div className="w-full">
      <SubHeader>Update MusicBrainz ID</SubHeader>
      <div className="flex gap-2 w-3/5">
        <input
          type="text"
          aria-label="MusicBrainz ID"
          placeholder="Update MusicBrainz ID"
          className="mx-auto text-fg bg-bg rounded-md p-3 flex-grow"
          value={input}
          onChange={(e) => setInput(e.target.value)}
        />
        <AsyncButton loading={updateMutation.isPending} onClick={handleUpdateMbzID}>
          Submit
        </AsyncButton>
      </div>
      {err && <p className="text-error">{err}</p>}
      {success && <p className="text-success">{success}</p>}
    </div>
  );
}
