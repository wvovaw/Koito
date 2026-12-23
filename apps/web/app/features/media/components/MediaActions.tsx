import { Edit, ImageIcon, Merge, Plus, Trash } from "lucide-react";

import type { MediaType } from "../model/query";
import type { MediaModalKind } from "./MediaModals";

interface Props {
  type: MediaType;
  iconSize: number;
  onOpenModal: (kind: MediaModalKind) => void;
}

export function MediaActions(props: Props) {
  return (
    <>
      {props.type === "Track" && (
        <button
          type="button"
          title="Add Listen"
          aria-label="Add Listen"
          className="hover:cursor-pointer"
          onClick={() => props.onOpenModal("add-listen")}
        >
          <Plus size={props.iconSize} className="hover:stroke-fg-secondary" />
        </button>
      )}
      <button
        type="button"
        title="Edit Item"
        aria-label="Edit Item"
        className="hover:cursor-pointer"
        onClick={() => props.onOpenModal("edit")}
      >
        <Edit size={props.iconSize} className="hover:stroke-fg-secondary" />
      </button>
      {props.type !== "Track" && (
        <button
          type="button"
          title="Replace Image"
          aria-label="Replace Image"
          className="hover:cursor-pointer"
          onClick={() => props.onOpenModal("image")}
        >
          <ImageIcon size={props.iconSize} className="hover:stroke-fg-secondary" />
        </button>
      )}
      <button
        type="button"
        title="Merge Items"
        aria-label="Merge Items"
        className="hover:cursor-pointer"
        onClick={() => props.onOpenModal("merge")}
      >
        <Merge size={props.iconSize} className="hover:stroke-fg-secondary" />
      </button>
      <button
        type="button"
        title="Delete Item"
        aria-label="Delete Item"
        className="hover:cursor-pointer"
        onClick={() => props.onOpenModal("delete")}
      >
        <Trash size={props.iconSize} className="hover:stroke-fg-secondary" />
      </button>
    </>
  );
}
