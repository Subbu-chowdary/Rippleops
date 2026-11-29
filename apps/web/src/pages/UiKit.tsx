import { Inbox, Mic, Settings } from "lucide-react";
import { Button, Card, EmptyState, IconButton, PageContainer, SkeletonText, StatusChip } from "../components/ui";
import { ThemeControls } from "../components/ThemeControls";

const SCALE = [
  ["text-xs", "12 meta"],
  ["text-sm", "14 dense UI"],
  ["text-base", "16 prose"],
  ["text-lg", "18 h3"],
  ["text-xl", "22 h2"],
  ["text-2xl", "28 h1"],
  ["text-3xl", "36 display"],
] as const;

/** Reference page for the design system (primitives in both themes). Not linked from the app. */
export function UiKit() {
  return (
    <div className="min-h-screen bg-canvas text-fg">
      <PageContainer className="space-y-8">
        <header className="space-y-3">
          <h1 className="text-2xl font-semibold">Design system</h1>
          <p className="max-w-[68ch] text-base text-muted">
            One type scale, three radii, flat surfaces and a 4px spacing grid. Every screen is built from these primitives.
          </p>
          <div className="max-w-sm">
            <ThemeControls />
          </div>
        </header>

        <section aria-labelledby="kit-type" className="space-y-2">
          <h2 id="kit-type" className="text-xl font-semibold">
            Type scale
          </h2>
          {SCALE.map(([cls, label]) => (
            <p key={cls} className={cls}>
              {label}: Line 3 compressor, LINE3-COMP <span className="tabular font-mono text-sm">MT-1042 · 3 in bin B-14</span>
            </p>
          ))}
        </section>

        <section aria-labelledby="kit-buttons" className="space-y-3">
          <h2 id="kit-buttons" className="text-xl font-semibold">
            Buttons
          </h2>
          <div className="flex flex-wrap items-center gap-3">
            <Button variant="primary">Create work order</Button>
            <Button>Secondary</Button>
            <Button variant="ghost">Ghost</Button>
            <Button variant="danger">Discard</Button>
            <Button variant="primary" size="lg">
              Confirm (56px)
            </Button>
            <IconButton label="Start voice">
              <Mic aria-hidden size={20} />
            </IconButton>
            <IconButton label="Settings" active>
              <Settings aria-hidden size={20} />
            </IconButton>
          </div>
        </section>

        <section aria-labelledby="kit-chips" className="space-y-3">
          <h2 id="kit-chips" className="text-xl font-semibold">
            Status chips
          </h2>
          <div className="flex flex-wrap gap-2">
            <StatusChip>Neutral</StatusChip>
            <StatusChip tone="ok" dot>
              Ready
            </StatusChip>
            <StatusChip tone="warn" dot>
              Syncing
            </StatusChip>
            <StatusChip tone="danger" dot>
              Needs reauth
            </StatusChip>
            <StatusChip tone="info">Gemini Live</StatusChip>
          </div>
        </section>

        <section aria-labelledby="kit-cards" className="space-y-3">
          <h2 id="kit-cards" className="text-xl font-semibold">
            Cards, loading and empty states
          </h2>
          <div className="grid gap-4 md:grid-cols-3">
            <Card>
              <h3 className="text-lg font-semibold">Card</h3>
              <p className="mt-1 text-sm text-muted">Flat surface, 1px line, 10px radius.</p>
            </Card>
            <Card>
              <SkeletonText label="Loading sources" />
            </Card>
            <Card padded={false}>
              <EmptyState icon={Inbox} title="No sources yet" description="Connect a source to start asking questions." action={<Button variant="primary">Connect a source</Button>} />
            </Card>
          </div>
        </section>
      </PageContainer>
    </div>
  );
}
