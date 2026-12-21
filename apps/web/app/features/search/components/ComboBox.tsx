import { useQuery } from "@tanstack/react-query";
import { useDeferredValue, useMemo, useState } from "react";

import type { SearchResponse } from "~/shared/api/client";

import { Combobox } from "~/shared/ui/Combobox";

import type { SearchItem } from "../model/results";

import { searchQueryOptions } from "../api/queries";

interface Props {
  onSelection: (selection: SearchItem) => void;
  filterFunction: (r: SearchResponse) => SearchResponse;
}

function itemLabel(item: SearchItem): string {
  return "title" in item ? item.title : item.name;
}

function itemKey(item: SearchItem): string {
  const prefix = "name" in item ? "artist" : "album_id" in item ? "track" : "album";
  return `${prefix}-${item.id}`;
}

function itemToString(item: SearchItem | null): string {
  return item ? itemLabel(item) : "";
}

export default function ComboBox({ onSelection, filterFunction }: Props) {
  const [query, setQuery] = useState("");
  const deferredQuery = useDeferredValue(query);

  const { data: searchData } = useQuery(searchQueryOptions(deferredQuery));

  const data = useMemo<SearchItem[]>(() => {
    if (!deferredQuery || !searchData) return [];
    const filtered = filterFunction({
      ...searchData,
      artists: [...(searchData.artists ?? [])],
      albums: [...(searchData.albums ?? [])],
      tracks: [...(searchData.tracks ?? [])],
    });
    return [...(filtered.artists ?? []), ...(filtered.albums ?? []), ...(filtered.tracks ?? [])];
  }, [deferredQuery, searchData, filterFunction]);

  return (
    <Combobox
      items={data}
      itemToString={itemToString}
      itemKey={itemKey}
      inputValue={query}
      onInputValueChange={setQuery}
      onSelectedItemChange={(selectedItem) => {
        if (!selectedItem) return;
        setQuery(itemLabel(selectedItem));
        onSelection(selectedItem);
      }}
      ariaLabel="Add an artist"
      placeholder="Add an artist"
      className="flex-grow"
      inputClassName="mx-auto text-fg bg-bg rounded-md p-3 w-full"
      menuClassName="bg-bg rounded-b-md p-3 absolute"
      itemClassName="text-fg py-2 px-3 rounded-md shadow-sm cursor-pointer hover:bg-bg-tertiary"
    />
  );
}
