import { useMutation, useQueryClient } from "@tanstack/react-query";

import { updateMusicBrainzId } from "~/shared/api/operations";

import { unresolvedArtistsKeys } from "./keys";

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
      void queryClient.invalidateQueries({ queryKey: ["artist-countries"] });
      void queryClient.invalidateQueries({ queryKey: ["artist", variables.id] });
    },
  });
}
