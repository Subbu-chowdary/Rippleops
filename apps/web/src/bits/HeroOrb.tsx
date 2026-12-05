import { useReducedMotion } from "motion/react";
import { useMemo } from "react";
import Orb from "./reactbits/Orb";

/**
 * The React Bits Orb (plain WebGL) for the Ask page, in the brand's indigo, on the page's own background colour so
 * it sits on the page in either theme. It brightens while the assistant is live. Loaded lazily, so it costs nothing
 * on first load; the static mark shows with reduced motion or while it loads.
 */
export default function HeroOrb({ live = false, size = "h-24 w-24" }: { live?: boolean; size?: string }) {
  const reduce = useReducedMotion();
  const bg = useMemo(() => getComputedStyle(document.documentElement).getPropertyValue("--canvas").trim() || "#ffffff", []);
  return (
    <div aria-hidden className={size}>
      <Orb colors={["#343ced", "#8b90ff", "#c7c9ff"]} backgroundColor={bg} forceHoverState={live} hoverIntensity={0.4} followCursor={false} clickPulse={false} paused={!!reduce} />
    </div>
  );
}
