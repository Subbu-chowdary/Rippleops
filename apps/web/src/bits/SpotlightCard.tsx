import type { ButtonHTMLAttributes, ReactNode } from "react";
import RBSpotlightCard from "./reactbits/SpotlightCard";

/**
 * The React Bits Spotlight Card around a real button, so the card keeps its keyboard and screen-reader behaviour.
 * A low-strength light in the brand colour.
 */
export function SpotlightCard({ children, className = "", ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { children: ReactNode }) {
  return (
    <RBSpotlightCard spotlightColor="rgba(52, 60, 237, 0.12)" intensity={0.6} className="h-full rounded-xl">
      <button type="button" {...rest} className={className}>
        {children}
      </button>
    </RBSpotlightCard>
  );
}
