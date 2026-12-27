import { ImageOff } from "lucide-react";
import { useState, type CSSProperties } from "react";

const MISSING_IMAGE_ID = "00000000-0000-0000-0000-000000000000";

export function hasImage(src: string | null | undefined): src is string {
  return typeof src === "string" && src !== "" && !src.includes(MISSING_IMAGE_ID);
}

interface PlaceholderProps {
  alt: string;
  size?: number;
  className?: string;
  style?: CSSProperties;
}

export function ImagePlaceholder({ alt, size, className = "", style }: PlaceholderProps) {
  return (
    <div
      role="img"
      aria-label={alt}
      className={`flex shrink-0 items-center justify-center bg-bg-secondary text-fg-tertiary rounded-base border border-border ${className}`.trim()}
      style={{ ...(size ? { width: size, height: size } : {}), ...style }}
    >
      <ImageOff aria-hidden="true" className="w-1/3 max-w-16 h-auto" strokeWidth={1.5} />
    </div>
  );
}

interface Props {
  size?: number;
  src: string;
  alt: string;
  className?: string;
  srcset?: string;
  sizes?: string;
  lazy?: boolean;
}

export default function Image(props: Props) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  if (!hasImage(props.src) || failedSrc === props.src) {
    return <ImagePlaceholder alt={props.alt} size={props.size} className={props.className} />;
  }

  const classes = `shrink-0 rounded-base border border-border ${props.className ?? ""}`.trim();
  const dimensions = props.size === undefined ? undefined : { height: props.size, width: props.size };
  return (
    <img
      src={props.src}
      className={classes}
      alt={props.alt}
      style={dimensions}
      loading={props.lazy ? "lazy" : undefined}
      srcSet={props.srcset}
      sizes={props.sizes}
      onError={() => setFailedSrc(props.src)}
    />
  );
}
