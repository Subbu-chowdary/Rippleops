import { useEffect, useState } from "react";

/** Window size classes. They match the Tailwind screens: sm 640, lg 1024, xl 1440, 2xl 1920. */
export type SizeClass = "compact" | "medium" | "expanded" | "large" | "xl";

export function sizeClassFor(width: number): SizeClass {
  if (width < 640) return "compact";
  if (width < 1024) return "medium";
  if (width < 1440) return "expanded";
  if (width < 1920) return "large";
  return "xl";
}

export function useSizeClass(): SizeClass {
  const [size, setSize] = useState<SizeClass>(() => sizeClassFor(typeof window === "undefined" ? 1280 : window.innerWidth));
  useEffect(() => {
    const onResize = () => setSize(sizeClassFor(window.innerWidth));
    window.addEventListener("resize", onResize);
    onResize();
    return () => window.removeEventListener("resize", onResize);
  }, []);
  return size;
}
