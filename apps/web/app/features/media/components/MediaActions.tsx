import { Edit, ImageIcon, Merge, Plus, Trash } from "lucide-react";
import { useState } from "react";

import type { MergeFunc } from "~/shared/api/operations";

import type { MediaType } from "../model/query";
import type { MergeSearchCleanerFunc } from "../model/selectors";

import { MediaModals, type MediaModalKind } from "./MediaModals";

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

  return (
    <>
      {props.type === "Track" && (
        <button
          type="button"
          title="Add Listen"
          aria-label="Add Listen"
          className="hover:cursor-pointer"
          onClick={() => setActiveModal("add-listen")}
        >
          <Plus size={props.iconSize} className="hover:stroke-(--color-fg-secondary)" />
        </button>
      )}
      <button
        type="button"
        title="Edit Item"
        aria-label="Edit Item"
        className="hover:cursor-pointer"
        onClick={() => setActiveModal("edit")}
      >
        <Edit size={props.iconSize} className="hover:stroke-(--color-fg-secondary)" />
      </button>
      {props.type !== "Track" && (
        <button
          type="button"
          title="Replace Image"
          aria-label="Replace Image"
          className="hover:cursor-pointer"
          onClick={() => setActiveModal("image")}
        >
          <ImageIcon size={props.iconSize} className="hover:stroke-(--color-fg-secondary)" />
        </button>
      )}
      <button
        type="button"
        title="Merge Items"
        aria-label="Merge Items"
        className="hover:cursor-pointer"
        onClick={() => setActiveModal("merge")}
      >
        <Merge size={props.iconSize} className="hover:stroke-(--color-fg-secondary)" />
      </button>
      <button
        type="button"
        title="Delete Item"
        aria-label="Delete Item"
        className="hover:cursor-pointer"
        onClick={() => setActiveModal("delete")}
      >
        <Trash size={props.iconSize} className="hover:stroke-(--color-fg-secondary)" />
      </button>
      <MediaModals {...props} activeModal={activeModal} onClose={() => setActiveModal(null)} />
    </>
  );
}
