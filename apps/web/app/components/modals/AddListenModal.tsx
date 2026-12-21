import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { submitListen } from "~/shared/api/operations";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import { Modal } from "~/shared/ui/Modal";
import SubHeader from "~/shared/ui/SubHeader";

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
  trackid: number;
}

const pad = (n: number) => n.toString().padStart(2, "0");

const formatForDatetimeLocal = (d: Date) => {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

export default function AddListenModal({ open, setOpen, trackid }: Props) {
  const [ts, setTS] = useState<Date>(() => new Date());
  const [error, setError] = useState("");
  const queryClient = useQueryClient();

  const submitMutation = useMutation({
    mutationFn: () => submitListen(trackid, ts),
    onSuccess: () => {
      void queryClient.invalidateQueries();
      setOpen(false);
    },
    onError: (err) => setError(err instanceof Error ? err.message : String(err)),
  });

  const close = () => {
    setOpen(false);
  };

  const submit = () => {
    setError("");
    submitMutation.mutate();
  };

  return (
    <Modal isOpen={open} onClose={close}>
      <SubHeader>Add Listen</SubHeader>
      <div className="flex flex-col items-center gap-4">
        <input
          type="datetime-local"
          aria-label="Listen time"
          className="w-full mx-auto text-fg bg-bg rounded p-2"
          value={formatForDatetimeLocal(ts)}
          onChange={(e) => setTS(new Date(e.target.value))}
        />
        <AsyncButton loading={submitMutation.isPending} onClick={submit}>
          Submit
        </AsyncButton>
        <p className="text-error">{error}</p>
      </div>
    </Modal>
  );
}
