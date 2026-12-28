import { useMutation, useQueryClient } from "@tanstack/react-query";

import { mediaKeys } from "~/features/media";
import { worldMapKeys } from "~/features/world-map";
import { mergeArtists, updateMusicBrainzId } from "~/shared/api/operations";

import { artistResolutionCandidatesKeys, unresolvedArtistsKeys } from "./keys";

export interface UpdateArtistMbidVariables {
  id: number;
  mbid: string;
}

export function useUpdateArtistMbid() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, mbid }: UpdateArtistMbidVariables) => updateMusicBrainzId("artist", id, mbid),
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({ queryKey: unresolvedArtistsKeys.all });
      void queryClient.invalidateQueries({ queryKey: artistResolutionCandidatesKeys.artist(variables.id) });
      void queryClient.invalidateQueries({ queryKey: worldMapKeys.all });
      void queryClient.invalidateQueries({ queryKey: mediaKeys.artist(variables.id) });
    },
  });
}

export interface MergeArtistVariables {
  fromId: number;
  toId: number;
  transferMbid?: boolean;
}

export function useMergeArtist() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ fromId, toId, transferMbid }: MergeArtistVariables) => mergeArtists(fromId, toId, { transferMbid }),
    onSuccess: () => {
      void queryClient.invalidateQueries();
    },
  });
}
