# Voice mode and the framed shell: measured from the reference

Source: the Dribbble shot "Voice AI Assistant" (3200 by 2400 original). Everything below was measured from its pixels, then
reproduced as shares of the panel (CSS container units: `cqw` is 1% of the panel width, `cqh` 1% of its height), so the
proportions hold at any window size. `apps/web/src/components/ask/VoiceMode.tsx` and `src/styles/index.css` carry the numbers.

## The frame (share of the window)

| Part | Measured | In code |
|---|---|---|
| Panel inset from the window edge | 0.88% of window width | `--shell-gap: clamp(10px, 0.88vw, 18px)` |
| Panel corner radius | 0.97% | `--shell-radius: clamp(12px, 0.97vw, 18px)` |
| Sidebar width | 19.1% | `clamp(248px, 19.1vw, 330px)` (dark, 1440 and wider) |
| Panel size | 80.0% by 97.5% of the window | follows from the above |
| Frame colour | luminance 17 | `--frame: #111111` |
| Panel colour | luminance 23 | `--canvas: #171717` |
| Panel edge | 1px, luminance 41 (top edge 55) | `--shell-ring: rgba(255,255,255,.1)` |

## The voice screen (share of the panel)

| Part | Measured | In code |
|---|---|---|
| Sphere diameter | 28.1% of panel width | `28.1cqw` (never under 190px on a narrow screen) |
| Sphere centre | 37.2% down | `top: 37.2cqh` |
| Words block | 47% wide, 1.96% type, line height 1.3, four lines, from 59.2% | `47cqw`, `1.96cqw`, `1.3` |
| "Listening" | 1.22% type, centred at 85.7% | `1.22cqw`, `85.7cqh` |
| Control pill | 19.65% by 6.35%, from 88.6%, radius 1.2% | `19.65cqw`, `6.35cqw` |
| Pill buttons | close 7.4%, mic well 5.2%, settings 7% | |
| Title | 1.3% type, centred at 3.9% | |

## The sphere's brightness profile (share of its radius)

Core (to 62%) is the panel colour. Then it rises: 74% reads luminance 37, 80% reads 50, 86.5% reads 67, 93% reads 93, and
the rim peaks near 99% at 188 (about 74% white), falling to the panel colour by 106%. The reproduction is a radial gradient
with those stops; measured against it, the reproduction is within about 6 luminance steps everywhere and reaches 176 at the rim.

## Backdrop

Light falls from the top corners in soft beams leaning 22 degrees from vertical (top to the right), about 9% of the panel
width apart, fading out by two thirds of the way down, with a dark lane through the middle that leans the same way. Grain has a
standard deviation of about 3.8 luminance steps, applied as an overlay so the average brightness is unchanged.
Measured against the reproduction: the average luminance by height is 41, 35, 37, 29, 26, 24 (reference 41, 36, 35, 28, 23, 23).

## Not copied

The upgrade card (no tiers here), the user row at the bottom of the sidebar, the info, share and more icons in the panel
header (they would do nothing), the typeface (the project keeps Inter), and the fine dust specks in the grain.
