import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { apiClient, unwrap } from "~/shared/api/client";
import SubHeader from "~/shared/ui/SubHeader";

interface Props {
  id: number;
}

export default function SetVariousArtists({ id }: Props) {
  const [err, setErr] = useState("");
  const [success, setSuccess] = useState("");
  const queryClient = useQueryClient();

  const { isPending, isError, data, error } = useQuery({
    queryKey: ["album", id],
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/album/{id}", { params: { path: { id } } })),
  });

  const mutation = useMutation({
    mutationFn: async (val: boolean) =>
      unwrap(
        await apiClient.PATCH("/apis/web/v1/album/{id}", {
          params: { path: { id } },
          body: { is_various_artists: val },
        }),
      ),
    onMutate: () => {
      setErr("");
      setSuccess("");
    },
    onSuccess: async () => {
      setSuccess("Successfully updated album");
      await queryClient.invalidateQueries({ queryKey: ["album", id] });
    },
    onError: (caught) => {
      setErr(caught instanceof Error && caught.message ? caught.message : "Failed to update album");
    },
  });

  if (isError) {
    return <p className="text-error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  return (
    <div className="w-full">
      <SubHeader>Mark as Various Artists</SubHeader>
      <div className="flex flex-col gap-4">
        <select
          name="mark-various-artists"
          id="mark-various-artists"
          aria-label="Mark as Various Artists"
          className="w-30 px-3 py-2 rounded-md"
          value={String(data.is_various_artists)}
          disabled={mutation.isPending}
          onChange={(e) => {
            mutation.mutate(e.target.value === "true");
          }}
        >
          <option value="true">True</option>
          <option value="false">False</option>
        </select>
        {err && <p className="text-error">{err}</p>}
        {success && <p className="text-success">{success}</p>}
      </div>
    </div>
  );
}
