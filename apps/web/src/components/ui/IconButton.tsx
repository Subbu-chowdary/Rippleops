import type { ButtonHTMLAttributes, ReactNode } from "react";
import { cx } from "./cx";

type Props = Omit<ButtonHTMLAttributes<HTMLButtonElement>, "aria-label"> & {
  label: string;
  children: ReactNode;
  active?: boolean;
};

/** Icon-only control. The label is required so it always has an accessible name. */
export function IconButton({ label, children, active, className, type = "button", ...rest }: Props) {
  return (
    <button
      type={type}
      aria-label={label}
      title={label}
      {...rest}
      className={cx(
        "pressable touch inline-flex items-center justify-center rounded-md text-muted hover:bg-fg/[0.06] hover:text-fg disabled:opacity-50",
        active && "bg-fg/[0.08] text-fg",
        className,
      )}
    >
      {children}
    </button>
  );
}
