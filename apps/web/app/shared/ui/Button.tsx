import type { ComponentPropsWithoutRef } from "react";

export type ButtonVariant = "default" | "large" | "danger";

interface ButtonProps extends ComponentPropsWithoutRef<"button"> {
  variant?: ButtonVariant;
}

const variantClasses: Record<ButtonVariant, string> = {
  default: "default",
  large: "large-button",
  danger: "large-button danger",
};

export function Button({ variant = "large", className = "", type = "button", ...props }: ButtonProps) {
  return <button type={type} className={`${variantClasses[variant]} ${className}`.trim()} {...props} />;
}
