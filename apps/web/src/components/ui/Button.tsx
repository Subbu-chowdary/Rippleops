import type { ButtonHTMLAttributes } from "react";
import { cx } from "./cx";

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "ghost" | "danger";
  size?: "md" | "lg";
};

const VARIANT = {
  primary: "bg-primary text-on-primary hover:bg-blue-deep shadow-[0_1px_2px_rgba(10,2,39,0.06)]",
  secondary: "border border-line-control bg-surface text-fg hover:bg-sunken",
  ghost: "text-muted hover:bg-fg/[0.06] hover:text-fg",
  danger: "border border-danger/40 text-danger hover:bg-danger/10",
} as const;

/** md meets 44px touch targets; lg is the 56px size for gloved use and primary confirmations. */
export function Button({ variant = "secondary", size = "md", className, type = "button", ...rest }: ButtonProps) {
  return (
    <button
      type={type}
      {...rest}
      className={cx(
        "pressable inline-flex items-center justify-center gap-2 rounded-full font-medium disabled:cursor-not-allowed disabled:opacity-50",
        size === "lg" ? "min-h-14 px-6 text-base" : "touch px-4 text-sm",
        VARIANT[variant],
        className,
      )}
    />
  );
}
