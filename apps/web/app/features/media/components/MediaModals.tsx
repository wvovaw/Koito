import type { MergeFunc } from "~/shared/api/operations";

import AddListenModal from "~/components/modals/AddListenModal";

import type { MediaType } from "../model/query";
import type { MergeSearchCleanerFunc } from "../model/selectors";

import DeleteModal from "./modals/DeleteModal";
import EditModal from "./modals/EditModal/EditModal";
import ImageReplaceModal from "./modals/ImageReplaceModal";
import MergeModal from "./modals/MergeModal";

export type MediaModalKind = "add-listen" | "edit" | "image" | "merge" | "delete";

interface Props {
  type: MediaType;
  title: string;
  id: number;
  imgItemId: number;
  musicbrainzId: string | null;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
  activeModal: MediaModalKind | null;
  onClose: () => void;
}

export function MediaModals(props: Props) {
  const setOpen = (open: boolean) => {
    if (!open) props.onClose();
  };

  return (
    <>
      {props.type === "Track" && (
        <AddListenModal open={props.activeModal === "add-listen"} setOpen={setOpen} trackid={props.id} />
      )}
      <EditModal open={props.activeModal === "edit"} setOpen={setOpen} type={props.type.toLowerCase()} id={props.id} />
      <ImageReplaceModal
        open={props.activeModal === "image"}
        setOpen={setOpen}
        id={props.imgItemId}
        musicbrainzId={props.musicbrainzId}
        type={props.type === "Track" ? "Album" : props.type}
      />
      <MergeModal
        currentTitle={props.title}
        mergeFunc={props.mergeFunc}
        mergeCleanerFunc={props.mergeCleanerFunc}
        type={props.type}
        currentId={props.id}
        open={props.activeModal === "merge"}
        setOpen={setOpen}
      />
      <DeleteModal
        open={props.activeModal === "delete"}
        setOpen={setOpen}
        title={props.title}
        id={props.id}
        type={props.type}
      />
    </>
  );
}
