import { Link } from "react-router-dom";

export function PageHeader({
  eyebrow,
  title,
  description,
  crumbs,
  actions,
}: {
  eyebrow?: string;
  title: string;
  description?: string;
  crumbs?: { label: string; to?: string }[];
  actions?: React.ReactNode;
}) {
  return (
    <header className="mb-7 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        {crumbs && crumbs.length > 0 && (
          <nav className="mb-2 flex flex-wrap items-center gap-1.5 text-[12px] text-white/40">
            {crumbs.map((c, i) => (
              <span key={`${c.label}-${i}`} className="inline-flex items-center gap-1.5">
                {i > 0 && <span className="text-white/20">/</span>}
                {c.to ? (
                  <Link to={c.to} className="hover:text-white/70">
                    {c.label}
                  </Link>
                ) : (
                  <span className="text-white/55">{c.label}</span>
                )}
              </span>
            ))}
          </nav>
        )}
        {eyebrow && <p className="caption uppercase tracking-[0.18em] text-blue-soft/90">{eyebrow}</p>}
        <h1 className="font-display title-large mt-1 text-[28px] text-white md:text-[34px]">{title}</h1>
        {description && <p className="mt-2 max-w-2xl text-[14px] leading-relaxed text-white/55 md:text-[15px]">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </header>
  );
}
