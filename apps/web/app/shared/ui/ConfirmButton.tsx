import { useEffect, useRef, useState, type ReactNode } from "react";

import { AsyncButton, type AsyncButtonProps } from "./AsyncButton";

interface ConfirmButtonProps extends Omit<AsyncButtonProps, "children" | "onClick"> {
  children: ReactNode;
  onClick: () => void;
  confirmLabel?: ReactNode;
  confirmTimeout?: number;
}

export function ConfirmButton({
  children,
  confirmLabel = "Are you sure?",
  confirmTimeout = 3000,
  onClick,
  ...props
}: ConfirmButtonProps) {
  const [awaitingConfirm, setAwaitingConfirm] = useState(false);
  const timeoutRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => {
    return () => {
      if (timeoutRef.current !== undefined) clearTimeout(timeoutRef.current);
    };
  }, []);

  const handleClick = () => {
    if (!awaitingConfirm) {
      setAwaitingConfirm(true);
      timeoutRef.current = setTimeout(() => setAwaitingConfirm(false), confirmTimeout);
      return;
    }
    if (timeoutRef.current !== undefined) clearTimeout(timeoutRef.current);
    setAwaitingConfirm(false);
    onClick();
  };

  return (
    <AsyncButton {...props} onClick={handleClick}>
      {awaitingConfirm ? confirmLabel : children}
    </AsyncButton>
  );
}
