import { updateMbzId } from "api/api";
import { useState } from "react";

import { AsyncButton } from "~/components/AsyncButton";
import SubHeader from "~/components/primitives/SubHeader";

interface Props {
  type: string;
  id: number;
}

export default function UpdateMbzID({ type, id }: Props) {
  const [err, setError] = useState<string | undefined>();
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [success, setSuccess] = useState("");

  const handleUpdateMbzID = async () => {
    setError(undefined);
    if (input === "") {
      setError("no input");
      return;
    }
    setLoading(true);
    try {
      const r = await updateMbzId(type, id, input);
      if (r.ok) {
        setSuccess("successfully updated MusicBrainz ID");
      } else {
        const body = await r.json();
        setError(body.error);
      }
    } catch (error) {
      setError(error instanceof Error ? error.message : String(error));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="w-full">
      <SubHeader>Update MusicBrainz ID</SubHeader>
      <div className="flex gap-2 w-3/5">
        <input
          type="text"
          aria-label="MusicBrainz ID"
          placeholder="Update MusicBrainz ID"
          className="mx-auto fg bg rounded-md p-3 flex-grow"
          value={input}
          onChange={(e) => setInput(e.target.value)}
        />
        <AsyncButton loading={loading} onClick={handleUpdateMbzID}>
          Submit
        </AsyncButton>
      </div>
      {err && <p className="error">{err}</p>}
      {success && <p className="success">{success}</p>}
    </div>
  );
}
