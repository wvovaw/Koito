import { Link } from "react-router";

import { easedFadeGradient } from "~/shared/lib/color";
import Image, { hasImage, ImagePlaceholder } from "~/shared/ui/Image";

interface Props {
  to: string;
  onClick: React.MouseEventHandler<HTMLAnchorElement>;
  img: string;
  imgSize?: number;
  text: string;
  subtext?: string;
  compact?: boolean;
}

function SearchResultItem(props: Props) {
  return (
    <Link
      to={props.to}
      className={`flex items-center hover:text-fg-secondary min-w-0 ${
        props.compact ? "px-2 py-2 gap-2.5 text-sm" : "px-3 py-2 gap-3"
      }`}
      onClick={props.onClick}
    >
      <Image src={props.img} size={props.imgSize ? props.imgSize : 100} alt={props.text} />
      <div className="min-w-0 wrap-anywhere">
        {props.text}
        {props.subtext ? (
          <>
            <br />
            <span className="text-fg-secondary">{props.subtext}</span>
          </>
        ) : (
          ""
        )}
      </div>
    </Link>
  );
}

function SearchResultArtistItem(props: Props) {
  return (
    <Link to={props.to} className="flex gap-3 items-center w-full" onClick={props.onClick}>
      <div className="relative w-full">
        {hasImage(props.img) ? (
          <img
            src={props.img}
            style={{
              borderRadius: "var(--border-radius)",
            }}
            className="w-full aspect-square object-cover"
          />
        ) : (
          <ImagePlaceholder
            alt={props.text}
            className="w-full aspect-square"
            style={{ borderRadius: "var(--border-radius)" }}
          />
        )}
        <div
          className="absolute inset-0 border border-border"
          style={{
            backgroundImage: easedFadeGradient,
            borderRadius: "var(--border-radius)",
          }}
        />
        <div className="absolute bottom-3 left-3 pr-2">
          <h5 className="text-xl font-semibold line-clamp-3 wrap-anywhere text-shadow-lg">{props.text}</h5>
        </div>
      </div>
    </Link>
  );
}

export { SearchResultArtistItem, SearchResultItem };
