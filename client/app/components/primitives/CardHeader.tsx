import { Link } from "react-router";

interface Props {
  to?: string;
  isOffset?: boolean;
  right?: React.ReactNode;
  children: React.ReactNode;
}

export default function CardHeader({
  isOffset,
  children,
  to,
  right,
}: Props) {
  const ml = isOffset ? 24 : 0;
  const mb = right ? "" : "sm:mb-1";

  const content = to ? (
    <Link
      to={to}
      className={`text-(--color-fg-secondary) hover:text-(--color-fg) inline-block ${mb} group`}
    >
      <h2
        style={{
          marginLeft: ml || 0,
          fontSize: "var(--header-md)",
          fontWeight: 400,
          textTransform: "uppercase",
        }}
        className="hover:cursor-pointer"
      >
        {children}
        <span className="opacity-0 group-hover:opacity-100 transition-opacity">
          {to ? " →" : ""}
        </span>
      </h2>
    </Link>
  ) : (
    <h2
      style={{
        marginLeft: ml || 0,
        fontSize: "var(--header-md)",
        fontWeight: 400,
        textTransform: "uppercase",
      }}
      className={`color-fg-secondary inline-block ${mb}`}
    >
      {children}
    </h2>
  );

  if (!right) {
    return content;
  }

  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 sm:mb-1">
      {content}
      {right}
    </div>
  );
}
