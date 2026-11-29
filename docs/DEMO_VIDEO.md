# Demo video storyboard (about 2 minutes)

Record at 1440x900, light theme, with a headset. Run `make demo` first (and `make demo-conflict` before beat 5 if you want the conflict beat). Keep the Relate store visible at the end.

| Time | Screen | Say / do | Proves |
|---|---|---|---|
| 0:00 | Home | "Factory knowledge lives in tickets, SOPs and chat. RippleOps connects it in a Relate graph and answers by voice." Point at source health and the attention row. | Product, sources |
| 0:15 | Ask, empty | Tap the mic, ask in Telugu-English: *Line 3 compressor lo pressure drop vastundi, last time em chesaru?* | Real-time voice, code-switching |
| 0:35 | Ask, answer | Click source chip 1; evidence panel opens. Switch to Graph tab, then Trace tab. Point at the latency strip. | Grounded answer, graph path, visible latency |
| 0:55 | Ask | Interrupt: *Wait, seal stock unda?* Answer from Part to Bin. | Barge-in |
| 1:10 | Ask | *Work order create cheyyi, Ravi ki assign cheyyi.* Agent reads back and waits. Press Create work order, then Yes. | Confirmed real action, confirm-first |
| 1:30 | Graph | Open Graph for the machine, select the new work order node. | How it uses Relate |
| 1:45 | Terminal | `make inspect Q='"MATCH (w:WorkOrder) RETURN w.id"'` | Persistent, inspectable Relate store |
| 1:55 | Conflicts (optional) | Show two sources side by side, Confirm blocked until resolved. | Conflict handling |

Do not quote latency numbers measured against the simulator. Quote what the latency strip shows on a real key, after `make live-check` passes.
