import type { HTMLAttributes } from "react";
import { cx } from "./cx";

type Props = HTMLAttributes<HTMLDivElement> & { padded?: boolean };

export function Card({ padded = true, className, ...rest }: Props) {
  return <div {...rest} className={cx("rounded-xl border border-line bg-surface", padded && "p-4 md:p-5", className)} />;
}
