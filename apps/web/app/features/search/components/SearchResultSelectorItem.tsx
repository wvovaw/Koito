import { Check } from "lucide-react";

import Image from "~/shared/ui/Image";

interface Props {
  onClick: React.MouseEventHandler<HTMLButtonElement>;
  img: string;
  text: string;
  subtext?: string;
  active: boolean;
}

export default function SearchResultSelectorItem(props: Props) {
  return (
    <button
      type="button"
      className="px-3 py-4 flex gap-3 items-center hover:text-fg-secondary rounded-base hover:cursor-pointer w-full"
      style={{
        border: props.active ? "1px solid var(--color-fg-tertiary)" : "",
      }}
      onClick={props.onClick}
    >
      <Image src={props.img} size={75} alt={props.text} />
      <div className="flex min-w-0 flex-1 items-center justify-between">
        <div className="flex min-w-0 flex-1 flex-col items-start text-start wrap-anywhere">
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
        {props.active ? (
          <div className="shrink-0 px-2">
            <Check size={24} />
          </div>
        ) : (
          ""
        )}
      </div>
    </button>
  );
}
