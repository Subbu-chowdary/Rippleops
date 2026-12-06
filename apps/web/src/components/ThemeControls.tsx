import { useTheme, type ThemePref } from "../lib/theme";

const OPTIONS: { id: ThemePref; label: string }[] = [
  { id: "system", label: "System" },
  { id: "light", label: "Light" },
  { id: "dark", label: "Dark" },
];

export function ThemeControls() {
  const { pref, setPref, large, setLarge } = useTheme();
  return (
    <div className="space-y-3 text-sm">
      <div role="radiogroup" aria-label="Theme" className="grid grid-cols-3 gap-1 rounded-xl bg-fg/[0.06] p-1">
        {OPTIONS.map((o) => (
          <button
            key={o.id}
            type="button"
            role="radio"
            aria-checked={pref === o.id}
            onClick={() => setPref(o.id)}
            className={`touch rounded-md px-2 py-1.5 font-semibold transition ${
              pref === o.id ? "bg-primary text-on-primary" : "text-muted hover:bg-fg/[0.06]"
            }`}
          >
            {o.label}
          </button>
        ))}
      </div>
      <label className="flex cursor-pointer items-center gap-2 text-muted">
        <input type="checkbox" checked={large} onChange={(e) => setLarge(e.target.checked)} />
        Large controls (gloves, on the move)
      </label>
    </div>
  );
}
