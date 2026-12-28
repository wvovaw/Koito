import type { ReactNode } from "react";

import { musicBrainzSearchUrl } from "../model/unresolved";

interface Props {
  artistName: string;
  className: string;
  title?: string;
  ariaLabel?: string;
  children: ReactNode;
}

export function MusicBrainzSearchLink({ artistName, className, title, ariaLabel, children }: Props) {
  return (
    <a
      href={musicBrainzSearchUrl(artistName)}
      target="_blank"
      rel="noreferrer"
      title={title}
      aria-label={ariaLabel}
      className={className}
    >
      {children}
    </a>
  );
}
