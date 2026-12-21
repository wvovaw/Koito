import { useQueryClient } from "@tanstack/react-query";
import { Edit, ImageIcon, Merge, Plus, Trash } from "lucide-react";
import React, { useCallback, useEffect, useState } from "react";
import { Link, useRevalidator } from "react-router";

import type { ImageList, SearchResponse } from "~/shared/api/client";
import type { MergeFunc, MergeOptions } from "~/shared/api/operations";

import ActivityGrid from "~/components/ActivityGrid";
import MbzIcon from "~/components/icons/MbzIcon";
import ImageDropHandler from "~/components/ImageDropHandler";
import InterestGraph from "~/components/InterestGraph";
import AddListenModal from "~/components/modals/AddListenModal";
import DeleteModal from "~/components/modals/DeleteModal";
import EditModal from "~/components/modals/EditModal/EditModal";
import ImageReplaceModal from "~/components/modals/ImageReplaceModal";
import MergeModal from "~/components/modals/MergeModal";
import useWindowWidth from "~/shared/hooks/useWindowWidth";
import { averageColor, toRgba } from "~/shared/lib/color";
import { timeListenedString } from "~/shared/lib/utils";
import { useAppContext } from "~/shared/providers/AppProvider";

export type { MergeFunc, MergeOptions };
export type MergeSearchCleanerFunc = (r: SearchResponse, id: number) => SearchResponse;

interface Props {
  type: "Track" | "Album" | "Artist";
  title: string;
  img: ImageList;
  id: number;
  rank: number;
  musicbrainzId: string | null;
  listenCount: number;
  timeListened: number;
  firstListen: number; // unix
  imgItemId: number;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
  children: React.ReactNode;
  subContent: React.ReactNode;
}

export default function MediaLayout(props: Props) {
  const [bgColor, setBgColor] = useState<string>("(--color-bg)");
  const [mergeModalOpen, setMergeModalOpen] = useState(false);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [imageModalOpen, setImageModalOpen] = useState(false);
  const [renameModalOpen, setRenameModalOpen] = useState(false);
  const [addListenModalOpen, setAddListenModalOpen] = useState(false);
  const { user } = useAppContext();
  const queryClient = useQueryClient();
  const { revalidate } = useRevalidator();

  const replaceImageCallback = useCallback(() => {
    void queryClient.invalidateQueries();
    void revalidate();
  }, [queryClient, revalidate]);

  useEffect(() => {
    averageColor(props.img.xs)
      .then((color) => {
        setBgColor(toRgba(color));
      })
      .catch(() => {});
  }, [props.img]);

  const title = `${props.title} - Koito`;

  const mobileIconSize = 22;
  const normalIconSize = 30;

  let vw = useWindowWidth();

  let iconSize = vw > 768 ? normalIconSize : mobileIconSize;

  const mobileTopMarginClass = user || props.musicbrainzId ? "mt-12" : "mt-4";

  const headersizeclass = props.title.length > 28 ? "text-2xl lg:text-5xl" : "text-3xl lg:text-7xl";

  return (
    <main
      className="relative w-full flex flex-col grow"
      style={{
        background: `linear-gradient(to bottom, ${bgColor}, transparent 800px)`,
      }}
    >
      <div className="pointer-events-none absolute inset-x-0 top-0 h-[460px] opacity-40 [mask-image:linear-gradient(to_bottom,black_55%,transparent)]">
        <InterestGraph variant="background" type={props.type.toLowerCase()} id={props.id} />
      </div>
      <ImageDropHandler
        itemType={props.type === "Artist" ? "artist" : "album"}
        id={props.imgItemId}
        onComplete={replaceImageCallback}
      />
      <title>{title}</title>
      <meta property="og:title" content={title} />
      <meta name="description" content={title} />
      <div className={`relative z-10 mx-auto w-19/20 sm:w-auto sm:mx-10 sm:ml-10 ${mobileTopMarginClass} sm:mt-12`}>
        <div className="flex flex-col xl:flex-row gap-8 xl:gap-10 xl:items-start xl:justify-between sm:mb-6">
          <div className="flex gap-6 md:gap-8 flex-col md:flex-row md:items-start relative min-w-0 flex-1">
            <div className="flex flex-col items-center gap-3 shrink-0">
              <img
                fetchPriority="high"
                style={{ zIndex: 5 }}
                src={props.img.large}
                srcSet={`${props.img.large} 1x, ${props.img.xl} 2x`}
                sizes="(max-width: 480px) 280px, 385px"
                alt={props.title}
                className="md:w-[385px] rounded-(--border-radius) border w-[280px] h-auto"
              />
              <div className="flex gap-3 items-center">
                {props.musicbrainzId && (
                  <Link
                    title="View on MusicBrainz"
                    aria-label="View on MusicBrainz"
                    target="_blank"
                    to={`https://musicbrainz.org/${props.type.toLowerCase()}/${props.musicbrainzId}`}
                  >
                    <MbzIcon size={iconSize} hover />
                  </Link>
                )}
                {user && (
                  <>
                    {props.type === "Track" && (
                      <>
                        <button
                          type="button"
                          title="Add Listen"
                          aria-label="Add Listen"
                          className="hover:cursor-pointer"
                          onClick={() => setAddListenModalOpen(true)}
                        >
                          <Plus size={iconSize} className="hover:stroke-(--color-fg-secondary)" />
                        </button>
                        <AddListenModal open={addListenModalOpen} setOpen={setAddListenModalOpen} trackid={props.id} />
                      </>
                    )}
                    <button
                      type="button"
                      title="Edit Item"
                      aria-label="Edit Item"
                      className="hover:cursor-pointer"
                      onClick={() => setRenameModalOpen(true)}
                    >
                      <Edit size={iconSize} className="hover:stroke-(--color-fg-secondary)" />
                    </button>

                    {props.type !== "Track" && (
                      <button
                        type="button"
                        title="Replace Image"
                        aria-label="Replace Image"
                        className="hover:cursor-pointer"
                        onClick={() => setImageModalOpen(true)}
                      >
                        <ImageIcon size={iconSize} className="hover:stroke-(--color-fg-secondary)" />
                      </button>
                    )}
                    <button
                      type="button"
                      title="Merge Items"
                      aria-label="Merge Items"
                      className="hover:cursor-pointer"
                      onClick={() => setMergeModalOpen(true)}
                    >
                      <Merge size={iconSize} className="hover:stroke-(--color-fg-secondary)" />
                    </button>
                    <button
                      type="button"
                      title="Delete Item"
                      aria-label="Delete Item"
                      className="hover:cursor-pointer"
                      onClick={() => setDeleteModalOpen(true)}
                    >
                      <Trash size={iconSize} className="hover:stroke-(--color-fg-secondary)" />
                    </button>
                    <EditModal
                      open={renameModalOpen}
                      setOpen={setRenameModalOpen}
                      type={props.type.toLowerCase()}
                      id={props.id}
                    />
                    <ImageReplaceModal
                      open={imageModalOpen}
                      setOpen={setImageModalOpen}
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
                      open={mergeModalOpen}
                      setOpen={setMergeModalOpen}
                    />
                    <DeleteModal
                      open={deleteModalOpen}
                      setOpen={setDeleteModalOpen}
                      title={props.title}
                      id={props.id}
                      type={props.type}
                    />
                  </>
                )}
              </div>
            </div>
            <div className="flex flex-col items-start min-w-0 flex-1">
              <h3>{props.type}</h3>
              <div className="flex">
                <h5 className={`mt-2 sm:mt-4 mb-1 sm:mb-3 font-semibold ${headersizeclass}`}>
                  {props.title}
                  <span className="text-xl font-medium text-(--color-fg-secondary) pl-2">
                    {props.rank !== 0 && "#" + props.rank}
                  </span>
                </h5>
              </div>
              <div className="flex flex-col gap-1.5 items-start">
                {props.subContent}
                {props.listenCount > 0 && (
                  <p>
                    {props.listenCount} play{props.listenCount > 1 ? "s" : ""}
                  </p>
                )}
                {props.timeListened !== 0 && (
                  <p title={Math.floor(props.timeListened / 60 / 60) + " hours"}>
                    {timeListenedString(props.timeListened)}
                  </p>
                )}
                {props.firstListen > 0 && (
                  <p title={new Date(props.firstListen * 1000).toLocaleString()}>
                    Listening since {new Date(props.firstListen * 1000).toLocaleDateString()}
                  </p>
                )}
              </div>
            </div>
          </div>
          <div className="flex flex-col w-full xl:w-[420px] 2xl:w-[520px] shrink-0 min-w-0">
            <ActivityGrid
              configurable
              artistId={props.type === "Artist" ? props.id : undefined}
              albumId={props.type === "Album" ? props.id : undefined}
              trackId={props.type === "Track" ? props.id : undefined}
            />
          </div>
        </div>
        {props.children}
      </div>
    </main>
  );
}
