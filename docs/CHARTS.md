# Charts

One chart so far: **Runs per day** on an agent's details (Agents page, admins only). Columns per day for the last 14 days of the loaded runs, stacked by outcome.

| Series | Counts | Colour (light / dark) |
|---|---|---|
| Answered | answered, confirmed, waiting for a confirm | `--chart-answered` `#257de0` / `#338ced` |
| Refused | refused, blocked | `--chart-refused` `#f2a600` / `#d28e05` |
| Errors | error | `--chart-error` `#dc3c3d` / `#dc3c3d` |

Colours are tokens in `apps/web/src/styles/tokens.css`. The set was checked with the dataviz palette validator, light and dark: adjacent colour-blind separation and the normal-vision floor pass in both modes. One check is only a warning: amber on the light surface is 2.05:1 contrast, which the method allows when the chart also has visible labels or a table. This chart has a legend with totals, a keyboard-reachable readout and a "Show as table" view.

How it is built: columns are at most 24px wide with a 2px gap between stacked segments and a 4px rounded top; hairline grid; the readout sits in a band above the plot so it never covers a column; every column can be focused and announces its numbers; text uses text tokens, never the series colour; no animation.

Limits: it reads the 200 most recent runs the console loaded (`listRuns(..., 200)`), so a busy agent shows fewer than 14 days; days are in the browser's time zone; no zoom or date range.
