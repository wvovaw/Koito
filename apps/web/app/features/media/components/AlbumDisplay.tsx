import { Link } from "react-router";

import type { Album } from "~/shared/api/client";

import { formatPlays } from "~/shared/lib/utils";
import { hasImage, ImagePlaceholder } from "~/shared/ui/Image";

import { mediaPath } from "../model/query";

interface Props {
  album: Album;
  size: number;
}

export default function AlbumDisplay({ album, size }: Props) {
  const albumPath = mediaPath("Album", album.id);
  return (
    <div className="flex gap-3" key={album.id}>
      <div>
        <Link to={albumPath}>
          {hasImage(album.image.large) ? (
            <img src={album.image.large} alt={album.title} style={{ width: size }} />
          ) : (
            <ImagePlaceholder alt={album.title} size={size} />
          )}
        </Link>
      </div>
      <div className="flex flex-col items-start" style={{ width: size }}>
        <Link to={albumPath} className="hover:text-fg-secondary">
          <h4>{album.title}</h4>
        </Link>
        <p className="text-fg-secondary">{formatPlays(album.listen_count)}</p>
      </div>
    </div>
  );
}
