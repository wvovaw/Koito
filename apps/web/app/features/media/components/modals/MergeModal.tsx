import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowLeftRight } from "lucide-react";
import { useState } from "react";
import { useNavigate, useRevalidator } from "react-router";

import type { MergeFunc } from "~/shared/api/operations";

import { AsyncButton } from "~/shared/ui/AsyncButton";
import { Modal } from "~/shared/ui/Modal";
import SubHeader from "~/shared/ui/SubHeader";

import type { MergeSearchCleanerFunc } from "../../model/selectors";

import MergeComboBox, { type MergeTarget } from "../MergeComboBox";

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
  type: string;
  currentId: number;
  currentTitle: string;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
}

const EMPTY_TARGET: MergeTarget = { title: "", id: 0 };

export default function MergeModal(props: Props) {
  const [mergeTarget, setMergeTarget] = useState<MergeTarget>(EMPTY_TARGET);
  const [mergeOrderReversed, setMergeOrderReversed] = useState(false);
  const [replaceImage, setReplaceImage] = useState(false);
  const [createRedirect, setCreateRedirect] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [mergeWarning, setMergeWarning] = useState<string | undefined>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { revalidate } = useRevalidator();

  const closeMergeModal = () => {
    props.setOpen(false);
    setMergeOrderReversed(false);
    setMergeTarget(EMPTY_TARGET);
    setCreateRedirect(true);
    setMergeWarning(undefined);
    setError(undefined);
  };

  const toggleSelect = (target: MergeTarget | null) => {
    setMergeTarget(target ?? EMPTY_TARGET);
  };

  const finishMerge = () => {
    void queryClient.invalidateQueries();
    if (mergeOrderReversed) {
      void revalidate();
      closeMergeModal();
    } else {
      navigate(`/${props.type.toLowerCase()}/${mergeTarget.id}`);
      closeMergeModal();
    }
  };

  const mergeMutation = useMutation({
    mutationFn: (vars: { from: MergeTarget; to: MergeTarget }) =>
      props.mergeFunc(vars.from.id, vars.to.id, {
        replaceImage,
        createRedirect: props.type.toLowerCase() === "track" ? createRedirect : false,
      }),
    onMutate: () => {
      setError(undefined);
      setMergeWarning(undefined);
    },
    onSuccess: (result) => {
      // A track merge that had to keep conflicting listens on the source track
      // replies with 200 and a warning instead of the usual 204.
      if (result && result.conflicting_listens > 0 && result.message) {
        setMergeWarning(result.message);
        return;
      }
      finishMerge();
    },
    onError: (caught) => {
      setError(caught instanceof Error && caught.message ? caught.message : "Merge failed");
    },
  });

  const doMerge = () => {
    if (mergeTarget.id === 0) return;
    let from, to;
    if (!mergeOrderReversed) {
      from = { id: props.currentId, title: props.currentTitle };
      to = mergeTarget;
    } else {
      from = mergeTarget;
      to = { id: props.currentId, title: props.currentTitle };
    }
    mergeMutation.mutate({ from, to });
  };

  const combobox = (
    <span className={mergeOrderReversed ? "order-1" : "order-3"}>
      <MergeComboBox
        type={props.type}
        currentId={props.currentId}
        filterFunction={(r) => props.mergeCleanerFunc(r, props.currentId)}
        onSelect={toggleSelect}
      />
    </span>
  );

  return (
    <Modal isOpen={props.open} onClose={closeMergeModal}>
      <SubHeader>Merge {props.type}s</SubHeader>
      <div className="flex flex-col items-center">
        <p className="mt-5 mb-5 flex flex-wrap items-center justify-center gap-x-2 gap-y-2 text-center">
          <strong className={mergeOrderReversed ? "order-3" : "order-1"}>{props.currentTitle}</strong>
          <span className="order-2">will be merged into</span>
          {combobox}
        </p>
        <div className="flex flex-col items-center">
          {mergeWarning ? (
            <>
              <div className="text-warning text-center max-w-md">{mergeWarning}</div>
              <AsyncButton onClick={finishMerge}>Continue</AsyncButton>
            </>
          ) : (
            <div className="flex items-stretch gap-3">
              <button
                type="button"
                title="Reverse merge order"
                aria-label="Reverse merge order"
                aria-pressed={mergeOrderReversed}
                onClick={() => setMergeOrderReversed(!mergeOrderReversed)}
                className="large-button flex items-center hover:cursor-pointer"
                style={{
                  padding: "0.8rem 0.9rem",
                  background: mergeOrderReversed ? "var(--color-bg-tertiary)" : undefined,
                }}
              >
                <ArrowLeftRight size={18} />
              </button>
              <AsyncButton onClick={doMerge} loading={mergeMutation.isPending} disabled={mergeTarget.id === 0}>
                Merge Items
              </AsyncButton>
            </div>
          )}
          {error && <div className="text-error">{error}</div>}
          {props.type.toLowerCase() === "track" && (
            <div className="flex items-center gap-2 mt-3">
              <input
                type="checkbox"
                id="create-redirect"
                name="create-redirect"
                checked={createRedirect}
                onChange={() => setCreateRedirect(!createRedirect)}
              />
              <label htmlFor="create-redirect">Redirect future scrobbles to the kept track</label>
            </div>
          )}
          {(props.type.toLowerCase() === "album" || props.type.toLowerCase() === "artist") && (
            <div className="flex items-center gap-2 mt-3">
              <input
                type="checkbox"
                id="replace-image"
                name="replace-image"
                checked={replaceImage}
                onChange={() => setReplaceImage(!replaceImage)}
              />
              <label htmlFor="replace-image">Replace image</label>
            </div>
          )}
        </div>
      </div>
    </Modal>
  );
}
