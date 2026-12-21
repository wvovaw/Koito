import type { ReactNode } from "react";

import { Button } from "./Button";

export interface AsyncButtonProps {
  children: ReactNode;
  onClick?: () => void;
  loading?: boolean;
  disabled?: boolean;
  danger?: boolean;
  ariaLabel?: string;
  type?: "button" | "submit";
}

export function AsyncButton(props: AsyncButtonProps) {
  return (
    <Button
      variant={props.danger ? "danger" : "large"}
      onClick={props.onClick}
      type={props.type}
      disabled={props.loading || props.disabled}
      aria-label={props.ariaLabel}
      className="relative flex disabled:opacity-50 items-center"
    >
      <span className={props.loading ? "invisible" : "visible"}>{props.children}</span>
      {props.loading && (
        <span className="absolute inset-0 flex items-center justify-center">
          <span className="animate-spin h-4 w-4 border-2 border-white border-t-transparent rounded-full"></span>
        </span>
      )}
    </Button>
  );
}
