import React, { useCallback, useEffect, useRef } from "react";
import { NavLink } from "react-router";

import Popup from "../Popup";

interface Props {
  name: string;
  to?: string;
  onClick: () => void;
  children: React.ReactNode;
  modal: React.ReactNode;
  keyHint?: React.ReactNode;
  space?: number;
  externalLink?: boolean;
  /* true if the keyhint is an icon and not text */
  icon?: boolean;
  /* Warm data or code for this target after a short hover/focus intent. */
  onIntent?: () => void;
}

const INTENT_DELAY_MS = 100;

export default function SidebarItem({
  externalLink,
  space,
  keyHint,
  name,
  to,
  children,
  modal,
  onClick,
  icon,
  onIntent,
}: Props) {
  const classes =
    "hover:cursor-pointer hover:bg-bg-tertiary hover:text-fg transition duration-100 rounded-md p-2 inline-block";

  const intentTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const cancelIntent = useCallback(() => {
    if (intentTimer.current === null) return;
    clearTimeout(intentTimer.current);
    intentTimer.current = null;
  }, []);

  useEffect(() => cancelIntent, [cancelIntent]);

  const startIntent = useCallback(() => {
    if (!onIntent || intentTimer.current !== null) return;
    intentTimer.current = setTimeout(() => {
      intentTimer.current = null;
      onIntent();
    }, INTENT_DELAY_MS);
  }, [onIntent]);

  const intentHandlers = onIntent
    ? {
        onMouseEnter: startIntent,
        onMouseLeave: cancelIntent,
        onFocus: startIntent,
        onBlur: cancelIntent,
      }
    : {};

  const popupInner = keyHint ? (
    <div className="flex items-center gap-2">
      <span>{name}</span>
      {icon ? (
        <div>{keyHint}</div>
      ) : (
        <kbd className="px-1 text-sm rounded bg-bg-tertiary text-fg border border-fg">{keyHint}</kbd>
      )}
    </div>
  ) : (
    name
  );

  return (
    <>
      <Popup position="right" space={space ?? 20} inner={popupInner}>
        {to ? (
          <NavLink
            target={externalLink ? "_blank" : ""}
            className={classes}
            to={to}
            end={to === "/"}
            aria-label={name}
            prefetch="intent"
            {...intentHandlers}
          >
            {children}
          </NavLink>
        ) : (
          <button type="button" className={classes} onClick={() => onClick()} aria-label={name} {...intentHandlers}>
            {children}
          </button>
        )}
      </Popup>
      {modal}
    </>
  );
}
