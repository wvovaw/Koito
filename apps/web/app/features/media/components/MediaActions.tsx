import { Edit, ImageIcon, Merge, Plus, Trash } from "lucide-react";
import { lazy, useState } from "react";

import type { MergeFunc } from "~/shared/api/operations";

import { LazyBoundary } from "~/shared/ui/LazyBoundary";

import type { MediaType } from "../model/query";
import type { MergeSearchCleanerFunc } from "../model/selectors";
import type { MediaModalKind } from "./MediaModals";

const MediaModals = lazy(() => import("./MediaModals").then((module) => ({ default: module.MediaModals })));

interface Props {
  type: MediaType;
  title: string;
  id: number;
  imgItemId: number;
  musicbrainzId: string | null;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
  iconSize: number;
}

export function MediaActions(props: Props) {
  const [activeModal, setActiveModal] = useState<MediaModalKind | null>(null);
  const [modalsLoaded, setModalsLoaded] = useState(false);

  const openModal = (kind: MediaModalKind) => {
    setModalsLoaded(true);
    setActiveModal(kind);
  };

  return (
    <>
      {props.type === "Track" && (
        <button
          type="button"
          title="Add Listen"
          aria-label="Add Listen"
          className="hover:cursor-pointer"
          onClick={() => openModal("add-listen")}
        >
          <Plus size={props.iconSize} className="hover:stroke-fg-secondary" />
        </button>
      )}
      <button
        type="button"
        title="Edit Item"
        aria-label="Edit Item"
        className="hover:cursor-pointer"
        onClick={() => openModal("edit")}
      >
        <Edit size={props.iconSize} className="hover:stroke-fg-secondary" />
      </button>
      {props.type !== "Track" && (
        <button
          type="button"
          title="Replace Image"
          aria-label="Replace Image"
          className="hover:cursor-pointer"
          onClick={() => openModal("image")}
        >
          <ImageIcon size={props.iconSize} className="hover:stroke-fg-secondary" />
        </button>
      )}
      <button
        type="button"
        title="Merge Items"
        aria-label="Merge Items"
        className="hover:cursor-pointer"
        onClick={() => openModal("merge")}
      >
        <Merge size={props.iconSize} className="hover:stroke-fg-secondary" />
      </button>
      <button
        type="button"
        title="Delete Item"
        aria-label="Delete Item"
        className="hover:cursor-pointer"
        onClick={() => openModal("delete")}
      >
        <Trash size={props.iconSize} className="hover:stroke-fg-secondary" />
      </button>
      {modalsLoaded && (
        <LazyBoundary fallback={null}>
          <MediaModals {...props} activeModal={activeModal} onClose={() => setActiveModal(null)} />
        </LazyBoundary>
      )}
    </>
  );
}
