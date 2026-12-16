// ListensTable.tsx
import { useEffect, useState } from "react";
import ArtistLinks from "./ArtistLinks";
import Image from "./primitives/Image";
import { type Listen, type NowPlaying } from "api/api";
import { Link } from "react-router";
import { timeSince } from "~/utils/utils";
import { useAppContext } from "~/providers/AppProvider";
import { Merge, MoreHorizontal, Trash2 } from "lucide-react";

interface ListensTableProps {
  listens: Listen[];
  npData?: NowPlaying;
  showNP?: boolean;
  hideArtists?: boolean;
  onDelete: (listen: Listen) => void;
  onMerge?: (track: Listen["track"]) => void;
  className?: string;
}

export default function ListensTable({
  listens,
  npData,
  showNP,
  hideArtists,
  onDelete,
  onMerge,
  className = "mt-6",
}: ListensTableProps) {
  const { user } = useAppContext();
  // Deleting a listen is irreversible, so require a second click on the same
  // row. The confirmation resets after a short delay to avoid stale state.
  const [pendingDeleteId, setPendingDeleteId] = useState<number | null>(null);
  const [actionsOpenId, setActionsOpenId] = useState<number | null>(null);
  const imgColSizeClasses = "py-3 min-w-10 sm:min-w-12";
  const imgSize = 40;
  const timeColClasses = "text-(--color-fg-tertiary) pr-2 sm:pr-4 sm:text-sm";

  useEffect(() => {
    if (pendingDeleteId === null) return;
    const timeout = setTimeout(() => setPendingDeleteId(null), 3000);
    return () => clearTimeout(timeout);
  }, [pendingDeleteId]);

  const handleDeleteClick = (listen: Listen) => {
    if (pendingDeleteId !== listen.id) {
      setPendingDeleteId(listen.id);
      return;
    }
    setPendingDeleteId(null);
    onDelete(listen);
  };

  const actionButtons = (item: Listen) => (
    <>
      {onMerge && (
        <button
          onClick={() => onMerge(item.track)}
          className="text-(--color-fg-tertiary) hover:text-(--color-fg) inline-flex items-center justify-center min-h-6 min-w-6"
          aria-label="Merge track"
          title="Merge this track"
          hidden={!user}
        >
          <Merge size={16} />
        </button>
      )}
      <button
        onClick={() => handleDeleteClick(item)}
        className="text-(--color-fg-tertiary) hover:text-(--color-error) inline-flex items-center justify-center min-h-6 min-w-6"
        aria-label={
          pendingDeleteId === item.id ? "Confirm delete" : "Delete"
        }
        title={
          pendingDeleteId === item.id
            ? "Click again to delete this listen"
            : "Delete this listen"
        }
        hidden={!user}
      >
        {pendingDeleteId === item.id ? "Delete?" : <Trash2 size={16} />}
      </button>
    </>
  );

  return (
    <table className={`table border-collapse w-full ${className}`}>
      <tbody>
        {showNP && npData && (
          <tr className="group border-b border-(--color-bg-tertiary) relative last:border-b-0">
            <td className={imgColSizeClasses}>
              <Link to={`/track/${npData.track.id}`}>
                <Image
                  src={npData.track.image.small}
                  size={imgSize}
                  alt={npData.track.title}
                  lazy
                />
              </Link>
            </td>
            <td className="max-w-0 w-full px-2 py-2">
              <div>
                {!hideArtists && (
                  <>
                    <ArtistLinks artists={npData.track.artists} />
                    {" — "}
                  </>
                )}
                <Link
                  className="hover:text-(--color-fg-secondary)"
                  to={`/track/${npData.track.id}`}
                >
                  {npData.track.title}
                </Link>
              </div>
            </td>
            <td className={timeColClasses}>
              <div className="flex items-center justify-end gap-2 text-end">
                <div className="h-1.5 w-1.5 rounded-full bg-(--color-primary)" />
                {"Now Playing"}
              </div>
            </td>
          </tr>
        )}
        {listens.map((item) => (
          <tr
            key={item.id}
            className="group border-b border-(--color-bg-tertiary) relative last:border-b-0"
          >
            <td className={imgColSizeClasses}>
              <Link to={`/track/${item.track.id}`}>
                <Image
                  src={item.track.image.small}
                  size={imgSize}
                  alt={item.track.title}
                />
              </Link>
            </td>
            <td className="max-w-0 w-full px-2 py-2">
              <div>
                {!hideArtists && (
                  <>
                    <ArtistLinks artists={item.track.artists} />
                    {" — "}
                  </>
                )}
                <Link
                  className="hover:text-(--color-fg-secondary)"
                  to={`/track/${item.track.id}`}
                >
                  {item.track.title}
                </Link>
              </div>
            </td>
            <td
              className={`relative text-end whitespace-nowrap ${timeColClasses}`}
              title={new Date(item.time).toString()}
            >
              <span
                className={`inline-block transition-all duration-200 ${
                  pendingDeleteId === item.id
                    ? "translate-y-2.5 text-xs"
                    : "group-hover:translate-y-2.5 group-hover:text-xs"
                }`}
              >
                {timeSince(new Date(item.time))}
              </span>
              {actionsOpenId === item.id && (
                <div className="sm:hidden inline-flex items-center gap-1 align-middle">
                  {actionButtons(item)}
                </div>
              )}
              <button
                type="button"
                className="sm:hidden inline-flex h-8 w-8 items-center justify-center align-middle text-(--color-fg-tertiary) hover:text-(--color-fg)"
                aria-label="More actions"
                aria-expanded={actionsOpenId === item.id}
                onClick={() =>
                  setActionsOpenId((prev) =>
                    prev === item.id ? null : item.id
                  )
                }
              >
                <MoreHorizontal size={18} />
              </button>
              {/*
                Action buttons: fade in above the timestamp on row hover,
                while the timestamp itself shrinks into the bottom-right
                corner. On mobile they render inline next to "More actions".
              */}
              <div
                className={`absolute bottom-8 right-2 sm:right-4 hidden sm:flex items-center gap-2 transition-all duration-200 ${
                  pendingDeleteId === item.id
                    ? "opacity-100 visible"
                    : "opacity-0 invisible group-hover:opacity-100 group-hover:visible"
                }`}
              >
                {actionButtons(item)}
              </div>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
