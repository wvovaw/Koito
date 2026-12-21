import { useQueryClient } from "@tanstack/react-query";
import React, { useCallback } from "react";
import { useRevalidator } from "react-router";

import type { ImageList } from "~/shared/api/client";
import type { MergeFunc } from "~/shared/api/operations";

import useAverageGradient from "~/shared/hooks/useAverageGradient";
import { useAppContext } from "~/shared/providers/AppProvider";

import type { MediaType } from "../model/query";

import { getMediaImageDropTarget, type MergeSearchCleanerFunc } from "../model/selectors";
import ImageDropHandler from "./ImageDropHandler";
import LazyInterestGraph from "./LazyInterestGraph";
import { MediaActivity } from "./MediaActivity";
import { MediaHeader } from "./MediaHeader";

export interface MediaLayoutProps {
  type: MediaType;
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

export default function MediaLayout(props: MediaLayoutProps) {
  const bgColor = useAverageGradient(props.img.xs);
  const { user } = useAppContext();
  const queryClient = useQueryClient();
  const { revalidate } = useRevalidator();

  const replaceImageCallback = useCallback(() => {
    void queryClient.invalidateQueries();
    void revalidate();
  }, [queryClient, revalidate]);

  const title = `${props.title} - Koito`;
  const mobileTopMarginClass = user || props.musicbrainzId ? "mt-12" : "mt-4";
  const dropTarget = getMediaImageDropTarget(props.type, props.imgItemId);

  return (
    <main
      className="relative w-full flex flex-col grow"
      style={{
        background: `linear-gradient(to bottom, ${bgColor}, transparent 800px)`,
      }}
    >
      <div className="pointer-events-none absolute inset-x-0 top-0 h-[460px] opacity-40 [mask-image:linear-gradient(to_bottom,black_55%,transparent)]">
        <LazyInterestGraph variant="background" type={props.type.toLowerCase()} id={props.id} />
      </div>
      <ImageDropHandler itemType={dropTarget.itemType} id={dropTarget.id} onComplete={replaceImageCallback} />
      <title>{title}</title>
      <meta property="og:title" content={title} />
      <meta name="description" content={title} />
      <div className={`relative z-10 mx-auto w-19/20 sm:w-auto sm:mx-10 sm:ml-10 ${mobileTopMarginClass} sm:mt-12`}>
        <div className="flex flex-col xl:flex-row gap-8 xl:gap-10 xl:items-start xl:justify-between sm:mb-6">
          <MediaHeader
            type={props.type}
            title={props.title}
            img={props.img}
            id={props.id}
            rank={props.rank}
            musicbrainzId={props.musicbrainzId}
            listenCount={props.listenCount}
            timeListened={props.timeListened}
            firstListen={props.firstListen}
            imgItemId={props.imgItemId}
            mergeFunc={props.mergeFunc}
            mergeCleanerFunc={props.mergeCleanerFunc}
            subContent={props.subContent}
          />
          <MediaActivity type={props.type} id={props.id} />
        </div>
        {props.children}
      </div>
    </main>
  );
}
