import type { ButtonHTMLAttributes, ReactNode } from "react";
import RBSpotlightCard from "./reactbits/SpotlightCard";

/**
 * The React Bits Spotlight Card around a real button, so the card keeps its keyboard and screen-reader behaviour.
 * A low-strength light in the brand colour.
 */
export function SpotlightCard({ children, className = "", frame = "h-full rounded-xl", ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { children: ReactNode; frame?: string }) {
  return (
    // Only the light: its own padding, background, shadow and border would put a second box around our card.
    <RBSpotlightCard
      spotlightColor="rgba(52, 60, 237, 0.12)"
      intensity={0.6}
      className={frame}
      style={{ padding: 0, borderRadius: "0.75rem", ["--spotlight-card-surface" as string]: "transparent", ["--spotlight-card-shadow" as string]: "none", ["--spotlight-card-border" as string]: "transparent" }}
    >
      <button type="button" {...rest} className={className}>
        {children}
      </button>
    </RBSpotlightCard>
  );
}
