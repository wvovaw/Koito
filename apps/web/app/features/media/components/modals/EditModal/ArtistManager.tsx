import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash } from "lucide-react";
import { useCallback, useState } from "react";

import { ComboBox } from "~/features/search";
import { apiClient, unwrap, type Artist } from "~/shared/api/client";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import { ConfirmButton } from "~/shared/ui/ConfirmButton";
import SubHeader from "~/shared/ui/SubHeader";

async function getArtists(type: string, id: number) {
  switch (type.toLowerCase()) {
    case "album":
      return unwrap(await apiClient.GET("/apis/web/v1/album/{id}/artists", { params: { path: { id } } }));
    case "track":
      return unwrap(await apiClient.GET("/apis/web/v1/track/{id}/artists", { params: { path: { id } } }));
    default:
      throw new Error(`Unsupported artist manager type: ${type}`);
  }
}

async function setPrimaryArtist(type: string, id: number, artistId: number, isPrimary: boolean) {
  switch (type.toLowerCase()) {
    case "album":
      return unwrap(
        await apiClient.PATCH("/apis/web/v1/album/{id}/artists/{artist_id}", {
          params: { path: { id, artist_id: artistId } },
          body: { is_primary: isPrimary },
        }),
      );
    case "track":
      return unwrap(
        await apiClient.PATCH("/apis/web/v1/track/{id}/artists/{artist_id}", {
          params: { path: { id, artist_id: artistId } },
          body: { is_primary: isPrimary },
        }),
      );
    default:
      throw new Error(`Unsupported artist manager type: ${type}`);
  }
}

async function addTrackArtist(type: string, id: number, artistId: number) {
  if (type.toLowerCase() !== "track") {
    throw new Error(`Unsupported artist manager type: ${type}`);
  }
  return unwrap(
    await apiClient.POST("/apis/web/v1/track/{id}/artists", {
      params: { path: { id } },
      body: { artist_ids: [artistId] },
    }),
  );
}

async function deleteTrackArtist(type: string, id: number, artistId: number) {
  if (type.toLowerCase() !== "track") {
    throw new Error(`Unsupported artist manager type: ${type}`);
  }
  return unwrap(
    await apiClient.DELETE("/apis/web/v1/track/{id}/artists/{artist_id}", {
      params: { path: { id, artist_id: artistId } },
    }),
  );
}

interface Props {
  type: string;
  id: number;
}

export default function ArtistManager({ type, id }: Props) {
  const [err, setError] = useState<string>();
  const [addArtistTarget, setAddArtistTarget] = useState<Artist>();
  const queryClient = useQueryClient();
  const artistsQueryKey = ["get-artists-" + type.toLowerCase(), { id }];

  const { isPending, isError, data, error } = useQuery({
    queryKey: artistsQueryKey,
    queryFn: () => getArtists(type, id),
  });

  const invalidate = () => queryClient.invalidateQueries({ queryKey: artistsQueryKey });

  const primaryMutation = useMutation({
    mutationFn: (artist: Artist) => setPrimaryArtist(type, id, artist.id, true),
    onSuccess: invalidate,
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const addMutation = useMutation({
    mutationFn: (artist: Artist) => addTrackArtist(type, id, artist.id),
    onSuccess: invalidate,
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const deleteMutation = useMutation({
    mutationFn: (artistId: number) => deleteTrackArtist(type, id, artistId),
    onSuccess: invalidate,
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const loading = primaryMutation.isPending || addMutation.isPending || deleteMutation.isPending;

  const handleSelectArtist = useCallback((artist: Artist) => {
    setAddArtistTarget(artist);
  }, []);

  if (isError) {
    return <p className="text-error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  const displayData = data ?? [];

  const handleSetPrimary = (artist: Artist) => {
    setError(undefined);
    primaryMutation.mutate(artist);
  };

  const handleAddArtist = () => {
    setError(undefined);
    if (!addArtistTarget) {
      setError("no artist selected");
      return;
    }
    addMutation.mutate(addArtistTarget);
  };

  const handleDeleteArtist = (artist: number) => {
    setError(undefined);
    deleteMutation.mutate(artist);
  };

  return (
    <div className="w-full">
      <SubHeader>Artist Manager</SubHeader>
      <div className="flex flex-col gap-4">
        {displayData.map((v) => (
          <div className="flex gap-2" key={v.name}>
            <div className="bg-bg p-3 rounded-md flex-grow">{v.name}</div>
            <AsyncButton loading={loading} onClick={() => handleSetPrimary(v)} disabled={v.is_primary}>
              Set Primary
            </AsyncButton>
            {type == "track" && (
              <ConfirmButton
                loading={loading}
                onClick={() => handleDeleteArtist(v.id)}
                disabled={v.is_primary}
                danger
                ariaLabel="Remove artist"
              >
                <Trash size={16} />
              </ConfirmButton>
            )}
          </div>
        ))}
        {type == "track" && (
          <div className="flex gap-2 w-3/5">
            <ComboBox
              onSelection={(selection) => {
                if ("name" in selection) handleSelectArtist(selection);
              }}
              filterFunction={(r) => {
                r.albums = [];
                r.tracks = [];
                const ids = new Set(displayData.map((d) => d.id));
                r.artists = r.artists.filter((a) => !ids.has(a.id));
                return r;
              }}
            />
            <AsyncButton loading={loading} onClick={handleAddArtist}>
              Submit
            </AsyncButton>
          </div>
        )}
        {err && <p className="text-error">{err}</p>}
      </div>
    </div>
  );
}
