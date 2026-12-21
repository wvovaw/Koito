import { useQuery } from "@tanstack/react-query";
import { useDeferredValue, useState } from "react";

import { Modal } from "~/shared/ui/Modal";
import SubHeader from "~/shared/ui/SubHeader";

import { searchQueryOptions } from "../api/queries";
import SearchResults from "./SearchResults";

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
}

export default function SearchModal({ open, setOpen }: Props) {
  const [query, setQuery] = useState("");
  const deferredQuery = useDeferredValue(query);

  const { data } = useQuery(searchQueryOptions(deferredQuery));

  const closeSearchModal = () => {
    setOpen(false);
    setQuery("");
  };

  return (
    <Modal isOpen={open} onClose={closeSearchModal} maxW={600} align="top" ariaLabel="Search">
      <SubHeader isOffset>Search</SubHeader>
      <div className="border border-border bg-bg-secondary rounded-base p-6 w-full relative transition-all duration-100">
        <input
          type="text"
          autoFocus
          value={query}
          aria-label="Search for an artist, album, or track"
          placeholder="Search for an artist, album, or track"
          className="w-full mx-auto text-fg bg-bg rounded p-2"
          onChange={(e) => setQuery(e.target.value)}
        />
      </div>
      <SearchResults data={deferredQuery ? data : undefined} onSelect={closeSearchModal} />
    </Modal>
  );
}
