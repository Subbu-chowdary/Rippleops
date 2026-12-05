import { cx } from "./cx";

type Props = {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  disabled?: boolean;
  /** Why it is disabled, read out and shown on hover, so a locked switch is never a mystery. */
  reason?: string;
};

/** An on/off switch with a 44px target. Ink when on (the primary colour), a quiet track when off. */
export function Switch({ checked, onChange, label, disabled, reason }: Props) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      aria-description={disabled && reason ? reason : undefined}
      title={disabled && reason ? reason : undefined}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="pressable touch inline-flex shrink-0 items-center justify-center disabled:cursor-not-allowed disabled:opacity-50"
    >
      <span aria-hidden className={cx("relative inline-flex h-5 w-9 items-center rounded-full transition-colors", checked ? "bg-primary" : "bg-fg/15")}>
        <span className={cx("absolute h-4 w-4 rounded-full bg-surface shadow-sm transition-transform", checked ? "translate-x-[18px]" : "translate-x-0.5")} />
      </span>
    </button>
  );
}
