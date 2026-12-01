# Running RippleOps in a GitHub Codespace

A Codespace is a Linux machine GitHub runs for you, with Docker. It is a way to run the whole app without a server and without Docker on your own computer. It stops when idle and you pay nothing within the free monthly allowance.

**Status: written but never run in a real Codespace.** The commands match the repository's own Docker setup, which CI builds, but the first run may need a fix. Say what you see and we will fix it.

## What you need

- A GitHub account with access to this repository.
- A machine with at least **2 cores and 8 GB of memory** (the smallest standard Codespace). The stack runs Postgres, the graph database and seven services, and may not fit in less.
- Free allowance: GitHub's billing page lists 120 core-hours a month for free personal accounts (some guides say 60). A 2-core machine uses 2 core-hours per hour, so about 60 hours. A 4-core machine uses them twice as fast. Check your own usage under Settings > Billing.

## Steps

1. Optional, for voice and model answers: in GitHub, Settings > Codespaces, add a user setting named `GEMINI_API_KEY` with your key and allow it for this repository. Do this before you open the Codespace. Never paste the key into a file or a terminal command.
2. On the repository page choose Code > Codespaces > **New with options**, pick a machine with 8 GB or more, and create it.
3. In the Codespace terminal run:

   ```
   ./scripts/codespace-up.sh
   ```

   The first build takes several minutes. When it finishes it prints the console address.
4. Open the address, **sign up with the invite code `RIPPLE-DEMO`**, and open Ask. The demo knowledge graph is loaded.
5. When you are done, stop the Codespace (Code > Codespaces > the three dots > Stop). Idle ones stop by themselves after a while, but stopping early saves your allowance.

`./scripts/codespace-up.sh --down` stops the stack without stopping the Codespace.

## Sharing it

Forwarded ports are private to you. To let someone else try it, open the Ports tab, right-click port 5173 and set visibility to **Public**. Then:

- Anyone with the link can sign up (the invite code is public in this repository), so keep it public only while you are demonstrating, and set it back to Private afterwards.
- Do not load real plant data. This is the development profile, only with fresh random credentials for the session.
- The link works while the Codespace is running. It stops when the Codespace stops, so it is not a permanent site. For that you need a server (see the deploy notes).

HTTPS is provided by the forwarded address, so the browser allows the microphone for Gemini Live voice.

## Troubleshooting

- **Services restart or disappear:** the machine is too small. Make a Codespace with more memory. `docker compose ps` and `docker compose logs <service>` show what failed.
- **Reset everything:** `docker compose down -v` removes the database, then delete the `.env` file the script wrote (it is ignored by git) to get new credentials.
- **Production profile:** `RIPPLEOPS_ENV=production ./scripts/codespace-up.sh` (on a fresh `.env`) makes every route need a sign-in. It has not been run in a Codespace.
- **Voice:** without `GEMINI_API_KEY` typed questions work and spoken answers do not. To check a key, switch Ask to Gemini Live and speak a question; an invalid key shows an error in the console.

## Limits

Not tested on a real Codespace, not a permanent host, shared links are open to anyone who has them, and the 8 GB memory figure is an estimate, not a measurement.
