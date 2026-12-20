import { submitListen } from "api/api";
import { useState } from "react";
import { useNavigate } from "react-router";

import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";
import { Modal } from "./Modal";

interface Props {
  open: boolean;
  setOpen: Function;
  trackid: number;
}

const pad = (n: number) => n.toString().padStart(2, "0");

const formatForDatetimeLocal = (d: Date) => {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

export default function AddListenModal({ open, setOpen, trackid }: Props) {
  const [ts, setTS] = useState<Date>(new Date());
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const navigate = useNavigate();

  const close = () => {
    setOpen(false);
  };

  const submit = () => {
    setLoading(true);
    submitListen(trackid.toString(), ts).then((r) => {
      if (r.ok) {
        setLoading(false);
        navigate(0);
      } else {
        r.json().then((body) => setError(body.error));
        setLoading(false);
      }
    });
  };

  return (
    <Modal isOpen={open} onClose={close}>
      <SubHeader>Add Listen</SubHeader>
      <div className="flex flex-col items-center gap-4">
        <input
          type="datetime-local"
          aria-label="Listen time"
          className="w-full mx-auto fg bg rounded p-2"
          value={formatForDatetimeLocal(ts)}
          onChange={(e) => setTS(new Date(e.target.value))}
        />
        <AsyncButton loading={loading} onClick={submit}>
          Submit
        </AsyncButton>
        <p className="error">{error}</p>
      </div>
    </Modal>
  );
}
