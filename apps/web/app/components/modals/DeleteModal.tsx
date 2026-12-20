import { deleteItem } from "api/api";
import { useState } from "react";
import { useNavigate } from "react-router";

import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";
import { Modal } from "./Modal";

interface Props {
  open: boolean;
  setOpen: Function;
  title: string;
  id: number;
  type: string;
}

export default function DeleteModal({ open, setOpen, title, id, type }: Props) {
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();

  const doDelete = async () => {
    setLoading(true);
    try {
      const r = await deleteItem(type.toLowerCase(), id);
      if (r.ok) {
        navigate(-1);
      } else {
        console.error("Failed to delete item:", r.status);
      }
    } catch (err) {
      console.error("Failed to delete item:", err);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal isOpen={open} onClose={() => setOpen(false)}>
      <SubHeader>Delete "{title}"?</SubHeader>
      <p>This action is irreversible!</p>
      <div className="flex flex-col mt-3 items-center">
        <AsyncButton loading={loading} onClick={doDelete} danger>
          Yes, Delete It
        </AsyncButton>
      </div>
    </Modal>
  );
}
