import { Link } from "react-router";

import type { SimpleArtist } from "~/shared/api/client";

export default function ArtistLinks({ artists }: { artists: SimpleArtist[] }) {
  return (
    <>
      {artists.map((artist, index) => (
        <span key={artist.id} className="color-fg-secondary">
          <Link className="hover:text-(--color-fg-tertiary)" to={`/artist/${artist.id}`}>
            {artist.name}
          </Link>
          {index < artists.length - 1 ? ", " : ""}
        </span>
      ))}
    </>
  );
}
