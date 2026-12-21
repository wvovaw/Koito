import type { ReactNode } from "react";

import { Link } from "react-router";

import type { ImageList } from "~/shared/api/client";
import type { MergeFunc } from "~/shared/api/operations";

import MbzIcon from "~/components/icons/MbzIcon";
import useWindowWidth from "~/shared/hooks/useWindowWidth";
import { useAppContext } from "~/shared/providers/AppProvider";

import type { MediaType } from "../model/query";

import { getMusicBrainzUrl, type MergeSearchCleanerFunc } from "../model/selectors";
import { MediaActions } from "./MediaActions";
import { MediaStats } from "./MediaStats";

interface Props {
  type: MediaType;
  title: string;
  img: ImageList;
  id: number;
  rank: number;
  musicbrainzId: string | null;
  listenCount: number;
  timeListened: number;
  firstListen: number;
  imgItemId: number;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
  subContent: ReactNode;
}

const mobileIconSize = 22;
const normalIconSize = 30;

export function MediaHeader(props: Props) {
  const { user } = useAppContext();
  const vw = useWindowWidth();
  const iconSize = vw > 768 ? normalIconSize : mobileIconSize;
  const headersizeclass = props.title.length > 28 ? "text-2xl lg:text-5xl" : "text-3xl lg:text-7xl";

  return (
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
              to={getMusicBrainzUrl(props.type, props.musicbrainzId)}
            >
              <MbzIcon size={iconSize} hover />
            </Link>
          )}
          {user && (
            <MediaActions
              type={props.type}
              title={props.title}
              id={props.id}
              imgItemId={props.imgItemId}
              musicbrainzId={props.musicbrainzId}
              mergeFunc={props.mergeFunc}
              mergeCleanerFunc={props.mergeCleanerFunc}
              iconSize={iconSize}
            />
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
          <MediaStats
            listenCount={props.listenCount}
            timeListened={props.timeListened}
            firstListen={props.firstListen}
          />
        </div>
      </div>
    </div>
  );
}
