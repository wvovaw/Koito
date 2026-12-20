import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import SubHeader from "~/components/primitives/SubHeader";
import { apiClient, unwrap } from "~/shared/api/client";

interface Props {
  id: number;
}

export default function SetVariousArtists({ id }: Props) {
  const [err, setErr] = useState("");
  const [va, setVA] = useState(false);
  const [success, setSuccess] = useState("");
  const [loading, setLoading] = useState(false);
  const queryClient = useQueryClient();

  const { isPending, isError, data, error } = useQuery({
    queryKey: ["get-album", id],
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/album/{id}", { params: { path: { id } } })),
  });

  useEffect(() => {
    if (data) {
      setVA(data.is_various_artists);
    }
  }, [data]);

  if (isError) {
    return <p className="error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  const updateVA = async (val: boolean, previous: boolean) => {
    setErr("");
    setSuccess("");
    setLoading(true);
    try {
      await unwrap(
        await apiClient.PATCH("/apis/web/v1/album/{id}", {
          params: { path: { id } },
          body: { is_various_artists: val },
        }),
      );
      setSuccess("Successfully updated album");
      await queryClient.invalidateQueries({ queryKey: ["get-album", id] });
    } catch (caught) {
      setErr(caught instanceof Error && caught.message ? caught.message : "Failed to update album");
      setVA(previous);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="w-full">
      <SubHeader>Mark as Various Artists</SubHeader>
      <div className="flex flex-col gap-4">
        <select
          name="mark-various-artists"
          id="mark-various-artists"
          aria-label="Mark as Various Artists"
          className="w-30 px-3 py-2 rounded-md"
          value={va.toString()}
          disabled={loading}
          onChange={(e) => {
            const val = e.target.value === "true";
            const previous = va;
            setVA(val);
            void updateVA(val, previous);
          }}
        >
          <option value="true">True</option>
          <option value="false">False</option>
        </select>
        {err && <p className="error">{err}</p>}
        {success && <p className="success">{success}</p>}
      </div>
    </div>
  );
}
