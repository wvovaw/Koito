import type { RefObject } from "react";

import { useQuery } from "@tanstack/react-query";
import { useCallback, useDeferredValue, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";

import type { SearchResponse } from "~/shared/api/client";

import { search } from "~/shared/api/operations";
import { Combobox, type ComboboxRenderState } from "~/shared/ui/Combobox";
import Image from "~/shared/ui/Image";

export interface MergeTarget {
  id: number;
  title: string;
}

interface Option extends MergeTarget {
  subtitle?: string;
  image: string;
}

interface Props {
  type: string;
  currentId: number;
  filterFunction: (r: SearchResponse) => SearchResponse;
  onSelect: (selection: MergeTarget | null) => void;
}

interface MenuPosition {
  left: number;
  width: number;
  top?: number;
  bottom?: number;
  maxHeight: number;
}

function toOptions(data: SearchResponse): Option[] {
  const options: Option[] = [];

  for (const artist of data.artists ?? []) {
    options.push({
      id: artist.id,
      title: artist.name,
      image: artist.image.small,
    });
  }
  for (const album of data.albums ?? []) {
    options.push({
      id: album.id,
      title: album.title,
      subtitle: album.is_various_artists ? "Various Artists" : album.artists?.[0]?.name,
      image: album.image.small,
    });
  }
  for (const track of data.tracks ?? []) {
    options.push({
      id: track.id,
      title: track.title,
      subtitle: track.artists.map((a) => a.name).join(", ") || undefined,
      image: track.image.small,
    });
  }

  return options;
}

function MergeMenu({
  anchorRef,
  state,
}: {
  anchorRef: RefObject<HTMLSpanElement | null>;
  state: ComboboxRenderState<Option>;
}) {
  const { isOpen, items: options, highlightedIndex, getMenuProps, getItemProps } = state;
  const [menuPosition, setMenuPosition] = useState<MenuPosition | null>(null);
  const menuVisible = isOpen && options.length > 0;

  const updatePosition = useCallback(() => {
    const el = anchorRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const width = Math.max(rect.width, 264);
    const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
    const maxHeightLimit = 256;
    const spaceBelow = window.innerHeight - rect.bottom - 8;
    const spaceAbove = rect.top - 8;

    if (spaceBelow < 160 && spaceAbove > spaceBelow) {
      setMenuPosition({
        left,
        width,
        bottom: window.innerHeight - rect.top + 4,
        maxHeight: Math.max(80, Math.min(maxHeightLimit, spaceAbove)),
      });
    } else {
      setMenuPosition({
        left,
        width,
        top: rect.bottom + 4,
        maxHeight: Math.max(80, Math.min(maxHeightLimit, spaceBelow)),
      });
    }
  }, [anchorRef]);

  useLayoutEffect(() => {
    if (menuVisible) updatePosition();
  }, [menuVisible, updatePosition]);

  useEffect(() => {
    if (!menuVisible) return;
    window.addEventListener("resize", updatePosition);
    window.addEventListener("scroll", updatePosition, true);
    return () => {
      window.removeEventListener("resize", updatePosition);
      window.removeEventListener("scroll", updatePosition, true);
    };
  }, [menuVisible, updatePosition]);

  const menu = (
    <ul
      {...getMenuProps()}
      data-modal-layer
      style={
        menuVisible && menuPosition
          ? {
              position: "fixed",
              left: menuPosition.left,
              width: menuPosition.width,
              top: menuPosition.top,
              bottom: menuPosition.bottom,
              maxHeight: menuPosition.maxHeight,
            }
          : undefined
      }
      className={`z-[60] overflow-y-auto border bg-secondary rounded-(--border-radius) shadow-lg ${
        menuVisible && menuPosition ? "" : "hidden"
      }`}
    >
      {menuVisible &&
        menuPosition &&
        options.map((item, index) => (
          <li
            key={`${item.id}-${item.title}`}
            {...getItemProps({ item, index })}
            className={`flex items-center gap-3 px-3 py-2 cursor-pointer text-left ${
              highlightedIndex === index ? "bg-tertiary" : ""
            }`}
          >
            <Image src={item.image} size={40} alt={item.title} />
            <span className="flex min-w-0 flex-col">
              <span className="truncate">{item.title}</span>
              {item.subtitle && <span className="truncate text-xs color-fg-secondary">{item.subtitle}</span>}
            </span>
          </li>
        ))}
    </ul>
  );

  return typeof document !== "undefined" ? createPortal(menu, document.body) : menu;
}

function itemToString(item: Option | null): string {
  return item ? item.title : "";
}

function itemKey(item: Option): string {
  return `${item.id}-${item.title}`;
}

export default function MergeComboBox(props: Props) {
  const [query, setQuery] = useState("");
  const deferredQuery = useDeferredValue(query);
  const selectedTitleRef = useRef("");
  const anchorRef = useRef<HTMLSpanElement>(null);

  const { currentId, onSelect, filterFunction } = props;

  const q = deferredQuery.trim();
  const { data: searchData } = useQuery({
    queryKey: ["search", q, currentId],
    queryFn: () => search(q),
    enabled: q.length > 0,
  });

  const options = useMemo(() => {
    if (!q || !searchData) return [];
    const cloned = {
      ...searchData,
      artists: [...(searchData.artists ?? [])],
      albums: [...(searchData.albums ?? [])],
      tracks: [...(searchData.tracks ?? [])],
    };
    return toOptions(filterFunction(cloned));
  }, [q, searchData, filterFunction]);

  const article = props.type.toLowerCase()[0] === "a" ? "an" : "a";
  const inputLabel = `Search for ${article} ${props.type.toLowerCase()}`;

  return (
    <span ref={anchorRef} className="relative inline-block min-w-56 align-middle">
      <Combobox
        items={options}
        itemToString={itemToString}
        itemKey={itemKey}
        onInputValueChange={(value) => {
          setQuery(value);
          if (selectedTitleRef.current && value !== selectedTitleRef.current) {
            selectedTitleRef.current = "";
            onSelect(null);
          }
        }}
        onSelectedItemChange={(selectedItem) => {
          if (selectedItem) {
            selectedTitleRef.current = selectedItem.title;
            onSelect({ id: selectedItem.id, title: selectedItem.title });
          } else {
            selectedTitleRef.current = "";
            onSelect(null);
          }
        }}
        ariaLabel={inputLabel}
        placeholder={`${inputLabel}...`}
        autoFocus
        className="w-full"
        inputClassName="w-full fg bg border rounded-(--border-radius) px-3 py-1.5"
      >
        {(state) => <MergeMenu anchorRef={anchorRef} state={state} />}
      </Combobox>
    </span>
  );
}
