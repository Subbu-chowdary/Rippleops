import type { HTMLAttributes } from "react";
import { cx } from "./cx";

type Props = HTMLAttributes<HTMLDivElement> & { wide?: boolean };

/** Width policy for list and dashboard pages: fluid up to 1280px (1600px for tables), then centred. */
export function PageContainer({ wide, className, ...rest }: Props) {
  return <div {...rest} className={cx("mx-auto w-full px-4 py-6 md:px-6 xl:px-8", wide ? "max-w-[100rem]" : "max-w-7xl", className)} />;
}
