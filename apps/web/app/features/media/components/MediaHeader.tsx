import { lazy, useId, useState, type ReactNode } from "react";
import { Link } from "react-router";

import type { ImageList } from "~/shared/api/client";
import type { MergeFunc } from "~/shared/api/operations";

import MbzIcon from "~/components/icons/MbzIcon";
import useWindowWidth from "~/shared/hooks/useWindowWidth";
import { useAppContext } from "~/shared/providers/AppProvider";
import { hasImage, ImagePlaceholder } from "~/shared/ui/Image";
import { LazyBoundary } from "~/shared/ui/LazyBoundary";

import type { MediaType } from "../model/query";
import type { MediaModalKind } from "./MediaModals";

import { getMusicBrainzUrl, type MergeSearchCleanerFunc } from "../model/selectors";
import { MediaActions } from "./MediaActions";
import { MediaStats } from "./MediaStats";

const MediaModals = lazy(() => import("./MediaModals").then((module) => ({ default: module.MediaModals })));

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

function MissingMbidIcon({ size, onEdit }: { size: number; onEdit?: () => void }) {
  const [open, setOpen] = useState(false);
  const tooltipId = useId();
  const label = "MusicBrainz ID not set";
  const interactionClassName =
    "inline-flex rounded-sm focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-fg-tertiary";
  const interactionHandlers = {
    onMouseEnter: () => setOpen(true),
    onMouseLeave: () => setOpen(false),
    onFocus: () => setOpen(true),
    onBlur: () => setOpen(false),
  };
  const Tag = onEdit ? "button" : "span";
  const tagProps = onEdit
    ? { type: "button" as const, onClick: onEdit, className: `${interactionClassName} cursor-pointer` }
    : { role: "img", tabIndex: 0, className: interactionClassName };

  return (
    <span className="relative inline-flex">
      <Tag {...tagProps} aria-label={label} aria-describedby={open ? tooltipId : undefined} {...interactionHandlers}>
        <MbzIcon size={size} outline hover />
      </Tag>
      {open && (
        <span
          id={tooltipId}
          role="tooltip"
          className="pointer-events-none absolute left-0 top-full z-50 mt-2 whitespace-nowrap rounded-lg border border-border bg-bg px-3 py-2 text-center text-[13px] text-fg"
        >
          {label}
        </span>
      )}
    </span>
  );
}

export function MediaHeader(props: Props) {
  const { user } = useAppContext();
  const vw = useWindowWidth();
  const iconSize = vw > 768 ? normalIconSize : mobileIconSize;
  const headersizeclass = props.title.length > 28 ? "text-2xl lg:text-5xl" : "text-3xl lg:text-7xl";
  const [activeModal, setActiveModal] = useState<MediaModalKind | null>(null);
  const [modalsLoaded, setModalsLoaded] = useState(false);

  const openModal = (kind: MediaModalKind) => {
    setModalsLoaded(true);
    setActiveModal(kind);
  };

  return (
    <div className="flex gap-6 md:gap-8 flex-col md:flex-row md:items-start relative min-w-0 flex-1">
      <div className="flex flex-col items-center gap-3 shrink-0">
        {hasImage(props.img.large) ? (
          <img
            fetchPriority="high"
            style={{ zIndex: 5 }}
            src={props.img.large}
            srcSet={`${props.img.large} 1x, ${props.img.xl} 2x`}
            sizes="(max-width: 480px) 280px, 385px"
            alt={props.title}
            className="md:w-[385px] rounded-base border border-border w-[280px] h-auto"
          />
        ) : (
          <ImagePlaceholder alt={props.title} className="w-[280px] aspect-square md:w-[385px]" />
        )}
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
          {!props.musicbrainzId && props.type === "Artist" && (
            <MissingMbidIcon size={iconSize} onEdit={user ? () => openModal("edit") : undefined} />
          )}
          {user && <MediaActions type={props.type} iconSize={iconSize} onOpenModal={openModal} />}
        </div>
      </div>
      <div className="flex flex-col items-start min-w-0 flex-1">
        <h3>{props.type}</h3>
        <div className="flex">
          <h5 className={`mt-2 sm:mt-4 mb-1 sm:mb-3 font-semibold ${headersizeclass}`}>
            {props.title}
            <span className="text-xl font-medium text-fg-secondary pl-2">{props.rank !== 0 && "#" + props.rank}</span>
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
      {modalsLoaded && (
        <LazyBoundary fallback={null}>
          <MediaModals
            type={props.type}
            title={props.title}
            id={props.id}
            imgItemId={props.imgItemId}
            musicbrainzId={props.musicbrainzId}
            mergeFunc={props.mergeFunc}
            mergeCleanerFunc={props.mergeCleanerFunc}
            activeModal={activeModal}
            onClose={() => setActiveModal(null)}
          />
        </LazyBoundary>
      )}
    </div>
  );
}
