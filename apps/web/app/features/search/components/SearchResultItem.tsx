import { Link } from "react-router";

import { easedFadeGradient } from "~/shared/lib/color";
import Image from "~/shared/ui/Image";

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
      className={`flex w-full min-w-0 items-center hover:text-fg-secondary ${
        props.compact ? "px-2 py-2 gap-2.5 text-sm" : "px-3 py-2 gap-3"
      }`}
      onClick={props.onClick}
    >
      <Image src={props.img} size={props.imgSize ? props.imgSize : 100} alt={props.text} />
      <div className="min-w-0 flex-1 wrap-anywhere">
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
    <Link to={props.to} className="flex w-full min-w-0 items-center gap-3" onClick={props.onClick}>
      <div className="relative w-full min-w-0">
        <Image src={props.img} alt={props.text} className="aspect-square w-full object-cover" />
        <div
          className="absolute inset-0"
          style={{
            backgroundImage: easedFadeGradient,
            borderRadius: "var(--border-radius)",
          }}
        />
        <div className="absolute inset-x-3 bottom-3">
          <h5 className="line-clamp-3 text-xl font-semibold wrap-anywhere text-shadow-lg">{props.text}</h5>
        </div>
      </div>
    </Link>
  );
}

export { SearchResultArtistItem, SearchResultItem };
