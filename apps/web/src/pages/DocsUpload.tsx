import { Link } from "react-router-dom";
import { PageHeader } from "../components/PageHeader";
import { Card } from "../components/ui";

/** How documents reach the graph. Running the pipeline lives on Ingest runs, so there is one place to look. */
export function DocsUpload() {
  return (
    <div className="space-y-5">
      <PageHeader title="Documents" description="How your files and records reach the graph." />
      <Card className="space-y-3">
        <ol className="list-inside list-decimal space-y-2 text-sm text-muted">
          <li>
            Put files in <code className="font-mono text-fg">data/corpus/</code> on the server (PDF, Markdown, CSV or text), or connect a{" "}
            <Link to="/app/knowledge/connectors" className="font-semibold text-blue-soft underline underline-offset-2">source</Link> such as Google Drive, Jira, Slack or GitHub.
          </li>
          <li>
            Open{" "}
            <Link to="/app/knowledge/workflows" className="font-semibold text-blue-soft underline underline-offset-2">Ingest runs</Link> and run ingest to parse, chunk, embed and write them into the graph.
          </li>
          <li>
            <Link to="/app/ask" className="font-semibold text-blue-soft underline underline-offset-2">Ask</Link> a question. Answers cite the source they came from.
          </li>
        </ol>
        <p className="rounded-md border border-warn/40 bg-warn/10 px-3 py-2 text-sm text-fg">
          Uploading files from the browser is not available yet. Use a source or place files in the corpus folder.
        </p>
      </Card>
    </div>
  );
}
