import { Modal } from "~/shared/ui/Modal";

import AliasManager from "./AliasManager";
import ArtistManager from "./ArtistManager";
import SetVariousArtists from "./SetVariousArtist";
import SwapTitleArtist from "./SwapTitleArtist";
import UpdateMbzID from "./UpdateMbzID";

interface Props {
  type: string;
  id: number;
  open: boolean;
  setOpen: (open: boolean) => void;
}

export default function EditModal({ open, setOpen, type, id }: Props) {
  type = type.toLowerCase();

  const handleClose = () => {
    setOpen(false);
  };

  return (
    <Modal maxW={1000} isOpen={open} onClose={handleClose}>
      <div className="flex flex-col items-start gap-6 w-full">
        <AliasManager id={id} type={type} />
        {type === "album" && (
          <>
            <SetVariousArtists id={id} />
          </>
        )}
        {type !== "artist" && <ArtistManager id={id} type={type} />}
        {type === "track" && <SwapTitleArtist id={id} />}
        <UpdateMbzID type={type} id={id} />
      </div>
    </Modal>
  );
}
