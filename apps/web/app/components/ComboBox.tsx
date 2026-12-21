import { useQuery } from "@tanstack/react-query";
import { useDeferredValue, useMemo, useState } from "react";

import type { SearchResponse } from "~/shared/api/client";

import { search } from "~/shared/api/operations";
import { Combobox } from "~/shared/ui/Combobox";

export type ComboBoxItem =
  | NonNullable<SearchResponse["artists"]>[number]
  | NonNullable<SearchResponse["albums"]>[number]
  | NonNullable<SearchResponse["tracks"]>[number];

interface Props {
  onSelection: (selection: ComboBoxItem) => void;
  filterFunction: (r: SearchResponse) => SearchResponse;
}

function itemLabel(item: ComboBoxItem): string {
  return "title" in item ? item.title : item.name;
}

function itemKey(item: ComboBoxItem): string {
  const prefix = "name" in item ? "artist" : "album_id" in item ? "track" : "album";
  return `${prefix}-${item.id}`;
}

function itemToString(item: ComboBoxItem | null): string {
  return item ? itemLabel(item) : "";
}

export default function ComboBox({ onSelection, filterFunction }: Props) {
  const [query, setQuery] = useState("");
  const deferredQuery = useDeferredValue(query);

  const { data: searchData } = useQuery({
    queryKey: ["search", deferredQuery],
    queryFn: () => search(deferredQuery),
    enabled: deferredQuery.length > 0,
  });

  const data = useMemo<ComboBoxItem[]>(() => {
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
      inputClassName="mx-auto fg bg rounded-md p-3 w-full"
      menuClassName="bg rounded-b-md p-3 absolute"
      itemClassName="fg py-2 px-3 rounded-md shadow-sm cursor-pointer hover:bg-(--color-bg-tertiary)"
    />
  );
}
