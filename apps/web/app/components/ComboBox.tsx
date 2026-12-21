import { useQuery } from "@tanstack/react-query";
import { useCombobox } from "downshift";
import { useDeferredValue, useMemo, useState } from "react";

import type { SearchResponse } from "~/shared/api/client";

import { search } from "~/shared/api/operations";

interface Props {
  onSelection: (selection: any) => void;
  filterFunction: (r: SearchResponse) => SearchResponse;
}

export default function ComboBox({ onSelection, filterFunction }: Props) {
  const [query, setQuery] = useState("");
  const deferredQuery = useDeferredValue(query);

  const { data: searchData } = useQuery({
    queryKey: ["search", deferredQuery],
    queryFn: () => search(deferredQuery),
    enabled: deferredQuery.length > 0,
  });

  const data = useMemo<any[]>(() => {
    if (!deferredQuery || !searchData) return [];
    const filtered = filterFunction({
      ...searchData,
      artists: [...(searchData.artists ?? [])],
      albums: [...(searchData.albums ?? [])],
      tracks: [...(searchData.tracks ?? [])],
    });
    return [...(filtered.artists ?? []), ...(filtered.albums ?? []), ...(filtered.tracks ?? [])];
  }, [deferredQuery, searchData, filterFunction]);

  const { isOpen, getMenuProps, getInputProps, getItemProps, selectedItem } = useCombobox({
    items: data,
    itemToString(item) {
      return item ? item.title || item.name : "";
    },
    onInputValueChange: ({ inputValue }) => {
      setQuery(inputValue);
    },
    onSelectedItemChange: ({ selectedItem: newSelectedItem }) => {
      if (newSelectedItem) {
        setQuery(newSelectedItem.name);
        onSelection(selectedItem);
      }
    },
  });

  return (
    <div className="flex-grow">
      <input
        {...getInputProps()}
        value={query}
        aria-label="Add an artist"
        placeholder="Add an artist"
        className="mx-auto fg bg rounded-md p-3 w-full"
      />
      <ul {...getMenuProps()} className={`bg rounded-b-md p-3 absolute ${!(isOpen && data.length) && "hidden"}`}>
        {isOpen &&
          data &&
          data.map((item, index) => (
            <li
              className="fg py-2 px-3 rounded-md shadow-sm cursor-pointer hover:bg-(--color-bg-tertiary)"
              key={item.id}
              {...getItemProps({ item, index })}
            >
              {item.title || item.name}
            </li>
          ))}
      </ul>
    </div>
  );
}
