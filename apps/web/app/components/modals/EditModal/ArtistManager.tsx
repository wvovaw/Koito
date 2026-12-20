import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import ComboBox from "~/components/ComboBox";
import SubHeader from "~/components/primitives/SubHeader";
import { apiClient, unwrap, type Artist } from "~/shared/api/client";

import { AsyncButton } from "../../AsyncButton";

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
  const [loading, setLoading] = useState(false);
  const [err, setError] = useState<string>();
  const [displayData, setDisplayData] = useState<Artist[]>([]);
  const [addArtistTarget, setAddArtistTarget] = useState<Artist>();
  const queryClient = useQueryClient();

  const { isPending, isError, data, error } = useQuery({
    queryKey: ["get-artists-" + type.toLowerCase(), { id: id }],
    queryFn: () => getArtists(type, id),
  });

  const handleSelectArtist = useCallback(
    (artist: Artist) => {
      setAddArtistTarget(artist);
    },
    [type, id],
  );

  useEffect(() => {
    if (data) {
      setDisplayData(data);
    }
  }, [data]);

  if (isError) {
    return <p className="error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  const handleSetPrimary = async (artist: Artist, val: boolean) => {
    setError(undefined);
    setLoading(true);
    try {
      await setPrimaryArtist(type, id, artist.id, val);
      await queryClient.invalidateQueries({
        queryKey: ["get-artists-" + type.toLowerCase(), { id: id }],
      });
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setLoading(false);
    }
  };

  const handleAddArtist = async () => {
    setError(undefined);
    if (!addArtistTarget) {
      setError("no artist selected");
      return;
    }
    setLoading(true);
    try {
      await addTrackArtist(type, id, addArtistTarget.id);
      await queryClient.invalidateQueries({
        queryKey: ["get-artists-" + type.toLowerCase(), { id: id }],
      });
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setLoading(false);
    }
  };

  const handleDeleteArtist = async (artist: number) => {
    setError(undefined);
    setLoading(true);
    try {
      await deleteTrackArtist(type, id, artist);
      await queryClient.invalidateQueries({
        queryKey: ["get-artists-" + type.toLowerCase(), { id: id }],
      });
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="w-full">
      <SubHeader>Artist Manager</SubHeader>
      <div className="flex flex-col gap-4">
        {displayData.map((v) => (
          <div className="flex gap-2" key={v.name}>
            <div className="bg p-3 rounded-md flex-grow">{v.name}</div>
            <AsyncButton loading={loading} onClick={() => handleSetPrimary(v, true)} disabled={v.is_primary}>
              Set Primary
            </AsyncButton>
            {type == "track" && (
              <AsyncButton
                loading={loading}
                onClick={() => handleDeleteArtist(v.id)}
                confirm
                disabled={v.is_primary}
                danger
                ariaLabel="Remove artist"
              >
                <Trash size={16} />
              </AsyncButton>
            )}
          </div>
        ))}
        {type == "track" && (
          <div className="flex gap-2 w-3/5">
            <ComboBox
              onSelection={handleSelectArtist}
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
        {err && <p className="error">{err}</p>}
      </div>
    </div>
  );
}
