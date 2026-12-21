import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import type { Listen } from "~/shared/api/client";

import { deleteListen } from "~/shared/api/operations";

import { listensKeys } from "./keys";

export function useDeleteListen() {
  const queryClient = useQueryClient();
  const [deletedIds, setDeletedIds] = useState<Set<number>>(() => new Set());

  const mutation = useMutation({
    mutationFn: (listen: Listen) => deleteListen(listen.id),
    onSuccess: (_data, listen) => {
      setDeletedIds((prev) => new Set(prev).add(listen.id));
      void queryClient.invalidateQueries({ queryKey: listensKeys.all });
      void queryClient.invalidateQueries({ queryKey: listensKeys.lastAll });
    },
  });

  return { deletedIds, deleteListen: mutation.mutate };
}
