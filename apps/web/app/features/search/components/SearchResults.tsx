import { useState, type ReactNode } from "react";

import type { SearchResponse } from "~/shared/api/client";

import CardHeader from "~/shared/ui/CardHeader";

import {
  searchResultKey,
  searchResultPath,
  selectSearchResults,
  type SearchResult,
  type SearchResultKind,
} from "../model/results";
import { SearchResultArtistItem, SearchResultItem } from "./SearchResultItem";
import SearchResultSelectorItem from "./SearchResultSelectorItem";

interface Props {
  data?: SearchResponse;
  onSelect: (result: SearchResult | null) => void;
  selectorMode?: boolean;
}

const ITEM_CLASSES = "flex flex-col items-start bg-bg rounded w-full";
const CARD_CLASSES = "border border-border bg-bg-secondary rounded-base p-4 w-full";
const ALBUM_GRID_CLASSES = "grid grid-cols-1 gap-1 sm:grid-cols-2 sm:gap-2";
const TRACK_GRID_CLASSES = "grid grid-cols-1 gap-1 sm:grid-cols-2 sm:gap-2 md:grid-cols-3";
const HEADING_CLASSES = "mt-4 mb-2";

export default function SearchResults({ data, onSelect, selectorMode }: Props) {
  const [selectedKey, setSelectedKey] = useState<string | null>(null);

  if (!data) return <></>;

  const { artists, albums, tracks } = selectSearchResults(data);

  const selectItem = (result: SearchResult) => {
    const key = searchResultKey(result);
    if (selectedKey === key) {
      setSelectedKey(null);
      onSelect(null);
    } else {
      setSelectedKey(key);
      onSelect(result);
    }
  };

  const renderSection = (label: string, items: ReactNode) => (
    <div className="mt-2 sm:mt-4">
      {selectorMode ? <h3 className={HEADING_CLASSES}>{label}</h3> : <CardHeader isOffset>{label}</CardHeader>}
      <div className={selectorMode ? ITEM_CLASSES : CARD_CLASSES}>{items}</div>
    </div>
  );

  const renderResult = (result: SearchResult, kind: SearchResultKind) => {
    if (selectorMode) {
      return (
        <SearchResultSelectorItem
          key={searchResultKey(result)}
          onClick={() => selectItem(result)}
          text={result.title}
          subtext={result.subtitle}
          img={result.image}
          active={selectedKey === searchResultKey(result)}
        />
      );
    }

    const props = {
      key: searchResultKey(result),
      to: searchResultPath(result),
      onClick: () => onSelect(result),
      text: result.title,
      subtext: result.subtitle,
      img: result.image,
    };

    if (kind === "artist") {
      return <SearchResultArtistItem {...props} />;
    }

    return <SearchResultItem {...props} compact={kind === "track"} imgSize={kind === "track" ? 56 : undefined} />;
  };

  const renderItems = (results: SearchResult[], kind: SearchResultKind) => {
    const items = results.map((result) => renderResult(result, kind));
    if (kind === "artist") {
      return (
        <div
          className={
            selectorMode
              ? "p-2 flex flex-wrap gap-2 sm:gap-4"
              : "p-2 grid grid-cols-[repeat(auto-fit,minmax(140px,1fr))] gap-2 sm:gap-4"
          }
        >
          {items}
        </div>
      );
    }
    if (selectorMode) return items;
    return <div className={kind === "track" ? TRACK_GRID_CLASSES : ALBUM_GRID_CLASSES}>{items}</div>;
  };

  return (
    <div className="w-full">
      {artists.length > 0 && renderSection("Artists", renderItems(artists, "artist"))}
      {albums.length > 0 && renderSection("Albums", renderItems(albums, "album"))}
      {tracks.length > 0 && renderSection("Tracks", renderItems(tracks, "track"))}
    </div>
  );
}
