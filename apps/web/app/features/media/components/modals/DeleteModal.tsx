import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";

import { deleteCatalogItem } from "~/shared/api/operations";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import { Modal } from "~/shared/ui/Modal";
import SubHeader from "~/shared/ui/SubHeader";

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
  title: string;
  id: number;
  type: string;
}

export default function DeleteModal({ open, setOpen, title, id, type }: Props) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const deleteMutation = useMutation({
    mutationFn: () => deleteCatalogItem(type, id),
    onSuccess: () => {
      void queryClient.invalidateQueries();
      navigate(-1);
    },
    onError: (err) => {
      console.error("Failed to delete item:", err);
    },
  });

  const doDelete = () => {
    deleteMutation.mutate();
  };

  return (
    <Modal isOpen={open} onClose={() => setOpen(false)}>
      <SubHeader>Delete "{title}"?</SubHeader>
      <p>This action is irreversible!</p>
      <div className="flex flex-col mt-3 items-center">
        <AsyncButton loading={deleteMutation.isPending} onClick={doDelete} danger>
          Yes, Delete It
        </AsyncButton>
      </div>
    </Modal>
  );
}
