import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash } from "lucide-react";
import { useState } from "react";

import { createAlias, deleteAlias, getAliases, setPrimaryAlias } from "~/shared/api/operations";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import { ConfirmButton } from "~/shared/ui/ConfirmButton";
import SubHeader from "~/shared/ui/SubHeader";

interface Props {
  type: string;
  id: number;
}

export default function AliasManager({ type, id }: Props) {
  const [input, setInput] = useState("");
  const [err, setError] = useState<string>();
  const queryClient = useQueryClient();

  const { isPending, isError, data, error } = useQuery({
    queryKey: ["aliases", { type, id }],
    queryFn: () => getAliases(type, id),
  });

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ["aliases", { type, id }] });

  const primaryMutation = useMutation({
    mutationFn: (alias: string) => setPrimaryAlias(type, id, alias),
    onSuccess: invalidate,
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const createMutation = useMutation({
    mutationFn: (alias: string) => createAlias(type, id, alias),
    onSuccess: () => {
      setInput("");
      return invalidate();
    },
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const deleteMutation = useMutation({
    mutationFn: (alias: string) => deleteAlias(type, id, alias),
    onSuccess: invalidate,
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const loading = primaryMutation.isPending || createMutation.isPending || deleteMutation.isPending;

  if (isError) {
    return <p className="text-error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  const displayData = data ?? [];

  const handleSetPrimary = (alias: string) => {
    setError(undefined);
    primaryMutation.mutate(alias);
  };

  const handleNewAlias = () => {
    setError(undefined);
    if (input === "") {
      setError("no input");
      return;
    }
    createMutation.mutate(input);
  };

  const handleDeleteAlias = (alias: string) => {
    setError(undefined);
    deleteMutation.mutate(alias);
  };

  return (
    <div className="w-full">
      <SubHeader>Alias Manager</SubHeader>
      <div className="flex flex-col gap-4">
        {displayData.map((v) => (
          <div className="flex gap-2" key={v.alias}>
            <div className="bg-bg p-3 rounded-md flex-grow">
              {v.alias} (source: {v.source})
            </div>
            <AsyncButton loading={loading} onClick={() => handleSetPrimary(v.alias)} disabled={v.is_primary}>
              Set Primary
            </AsyncButton>
            <ConfirmButton
              loading={loading}
              onClick={() => handleDeleteAlias(v.alias)}
              disabled={v.is_primary}
              danger
              ariaLabel="Delete alias"
            >
              <Trash size={16} />
            </ConfirmButton>
          </div>
        ))}
        <div className="flex gap-2 w-3/5">
          <input
            type="text"
            aria-label="New alias"
            placeholder="Add a new alias"
            className="mx-auto text-fg bg-bg rounded-md p-3 flex-grow"
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <AsyncButton loading={loading} onClick={handleNewAlias}>
            Submit
          </AsyncButton>
        </div>
        {err && <p className="text-error">{err}</p>}
      </div>
    </div>
  );
}
