# Performance

> The speed budgets, how they are met, and how they are measured. A change that breaks a budget is a defect.

## Budgets

p95 on a home network. "Weak" is a TV browser, emulated with 6x CPU throttling.

| What | Desktop | Phone | Weak |
|---|---|---|---|
| Open the app again to something you can press | 150 ms | 200 ms | 400 ms |
| First ever open | 500 ms | 750 ms | 1.3 s |
| Press to visible response, anywhere | 50 ms | 50 ms | 100 ms |
| Keystroke to search results on screen | 40 ms | 60 ms | 110 ms |
| Frame while scrolling the guide or a poster wall | 8 ms | 16 ms | 16 ms |
| Open the guide to filled rows | 100 ms | 150 ms | 300 ms |
| Join something already in the house | 500 ms | 600 ms | 900 ms |
| Change to a channel that is not on | provider first byte plus 600 ms | plus 700 ms | plus 900 ms |
| Movie to picture | provider first byte plus 700 ms | plus 800 ms | plus 1.2 s |
| Seek inside what is in the house | 250 ms | 300 ms | 500 ms |
| Next episode when it was fetched ahead | 500 ms | 600 ms | 900 ms |

Server side, on the full catalog (9,300 live rows, 210,000 titles, 140,000 programs): any browse, guide or search answer in 5 ms p99; a full
rebuild of the snapshot in 15 s without slowing a request; under 700 MB resident; restart to first answer in 2 s.

Sizes, gzipped: first load of script 75 KB, styles 14 KB, fonts 90 KB (one file). The player library loads only when something plays. A guide window of 30
channels by 4 hours: 12 KB. A search answer: 6 KB.

## How

- **The read model is memory.** One immutable snapshot behind an atomic pointer. Handlers read it, never a database or the engine.
- **Opening again needs nobody.** The service worker's cache answers with the page and one script; the last boot and Home answers are read from this screen before anything
  is drawn, so the first drawing is the whole top of the page. One question then brings both anew (`/api/boot?with=home`). A new answer that says the same is the same object, so nothing
  is drawn twice. What can be old is not shown as now: see DESIGN.md, "Opening again".
- **Compiled ahead.** The first line of every script asks the browser to compile it while it arrives, on another thread, and to keep that. The service worker stores the server's
  own response, not a copy of it: the browser keeps the compiled form only beside an original.
- **Nothing early that nobody asked for.** Four seconds after the first screen a strong browser fetches the code of the player, the guide and the sheets, one after another and never while somebody
  presses something. A weak one fetches the player and nothing else: a remote rests on a link before it opens it, and that is when a page loads. Data is never fetched ahead without a sign.
- **No browser formatters.** `Intl` loads the rules of every calendar at the first use: 22 ms here, 130 on a weak screen. Times and numbers are written out by hand (`lib/format`).
- **Questions before changes.** Reading a position after a change lays the page out in the middle of a drawing. Focus, scroll buttons and reserves wait for the frame (`afterFrame`).
- **The guide writes nothing while the hours move.** Each row is drawn four hours ahead and drawn again when it is its turn, one or two in a frame; what arrives waits for the same turn.
  The first step makes the titles that will be cut sticky; on a weak screen they wait for the end (`lib/guide/paint.ts`, `paint.test.ts`).
- **Windows, not lists.** The guide and poster walls ask for what is visible plus one screen each way, and reuse rows. Never more than about 40 guide rows in the document.
- **Places are kept.** Where somebody is in the hundreds of titles of a page comes from memory until something is written (`store.CardPlaces`); it was half of the time of Home and of the shelves.
- **Prefetch data, never media.** Hovering a title for 120 ms fetches its page. Highlighting a channel fetches its programs. Only a press opens a stream.
- **Images at the size they are shown**, from our own cache, immutable, with the tone color behind them, lazy, async decoded. No layout shift.
- **The picture path is short.** Live segments are cut in process. The playlist request waits on the server for the first segment instead of polling. One `<video>` element lives for the whole visit.
- **Answer first, build after.** A press or a turn of the wheel moves what is already drawn; the rows in reserve are made once that frame is on screen.
- **Fetch ahead.** The next episode comes in while this one plays.

## Measuring

Two kinds of numbers. **Counts** do not depend on the machine and are tests: `e2e/specs/speed.spec.ts` (requests and scripts of a reopened Home, Home without a server, writes to the
page while the guide's hours move), `lib/guide/paint.test.ts` (rows touched in a step, rows an arrival touches), and `make size`. **Times** are measured by hand:

- `make bench` runs the Go benchmarks on the synthetic full-size catalog and fails on the server numbers. It counts processor time, not the clock.
- `node web/scripts/speed.mjs --base http://house:9292 --password "..."` opens Home again, walks along a shelf and opens the guide, on four screens. With `--against` it measures a second house in
  turn with the first, within the same minutes: the only fair comparison on a machine that does something else as well. It uses a browser with a disk, as people have, because
  compiled scripts are kept there.
- `node web/scripts/frames.mjs`, with the same arguments, scrolls the guide and counts the work of the page's thread for each frame, beyond that of a frame in which nothing moves.

How to read them on a shared machine:

- *best* of several runs is the machine's floor and is held against the budget; *middle* says how busy it was.
- Both scripts time a fixed piece of work before each run. `--rest` says how long that takes with nothing else going on (85 ms on the 2.3 GHz server these numbers are from), and "slowed six times" means six times slower than
  that, however busy the machine is right now.
- Script, style and layout time and their counts move far less than the clock. When only the clock changed, nothing changed.
- `about:blank` with one button needs 168 ms for its first drawing at 6x here. No page can be faster.

Press-to-picture is also measured in the app with `requestVideoFrameCallback` and shown in the nerd panel.

## Measured

On a shared 32 thread server from 2014 (2.3 GHz) without a graphics card, busy with other work (load 40 to 60), against the full-size synthetic panel (9,306 live rows, 157,000 movie
rows, 51,000 show rows), December 2026. Browser numbers are *best / middle* of five to seven runs in Chrome with software drawing, each taken in turn with the build before it.

| What | Before | Now | Budget |
|---|---|---|---|
| Open again, desktop | 228 / 292 ms | 113 / 141 ms | 150 ms |
| Open again, phone (2x) | 318 / 463 ms | 169 / 200 ms | 200 ms |
| Open again, TV (4x) | 718 / 951 ms | 242 / 273 ms | 400 ms |
| Open again, weak (6x) | 1,455 / 1,613 ms | 374 / 439 ms | 400 ms |
| requests to the server, scripts loaded | 7, 33 | 2, 1 | |
| Open the guide, desktop | 128 / 204 ms | 96 / 135 ms | 100 ms |
| Open the guide, phone (2x) | 144 / 184 ms | **164 / 234 ms** | 150 ms |
| Open the guide, TV (4x), weak (6x) | 334 / 413, 454 / 660 ms | 263 / 399, **477 / 556 ms** | 300 ms |
| Work per frame in the guide: rows, hours, both | 5.8, 6.6, 7.0 ms | 5.5, 4.9, 6.4 ms | 8 ms |
| The same at 6x: rows, hours, rows on a TV | 21.3, 26.9, 13.5 ms | **18 to 20**, 13, 11 to 14 ms | 16 ms |
| Press on a remote to the next tile: TV (4x), weak (6x) | 41 / 46, 72 / 83 ms | 43 / 54, 66 / 70 ms | 100 ms |
| Live channel that is not on, press to picture (the provider takes 2.6 s of it) | 2.9 to 3.2 s | 3.0 to 3.2 s | 3.2 s |
| of that, from the answer of `/api/play` to the first playlist request | 64 ms | 31 ms | |
| Home, shelves, events over HTTP, middle of 1,000 | 3.9, 4.7, 3.4 ms | 3.0, 3.5, 2.6 ms | |
| Home, shelves, events over HTTP, p99 at this load | 7.5, 8.2, 6.6 ms | 6.3, 6.8, 5.3 ms | 5 ms |
| Home, shelves, events, p99 processor time | 6.4, 4.9, 3.0 ms | 4.0, 3.0, 2.9 ms | 5 ms |

Channels whose sound or picture has to be made for a screen, on the same machine without a graphics card (load 30 to 60), from the provider's first byte to the first
segment in the player's hands, before and after both were made for each screen (medians of five; the HDR ones were not fitted to the screen before):

| Channel, and a screen that | Before | After |
|---|---|---|
| H.264 with AAC, plays it | 341 ms | 340 ms |
| H.264 with Dolby 5.1, needs stereo | 313 ms | 272 ms |
| HEVC 1080p50, needs H.264 | 1.6 to 1.8 s | 1.3 s |
| HDR 1080p50 (HLG), has none | 1.9 s | 1.6 s, 720p25 at first |
| HDR 2160p50 (HLG), has none | 2.6 to 3.6 s | 2.4 s, 720p25 |

In Chrome, from the press to the picture with a provider that takes 0.4 s: 0.68 s for the Dolby channel (0.81 before), 0.64 to 0.68 s for AAC (0.74 before), 0.8 s for the first
channel, both within its scatter. The first screen that needs another kind of sound than those already watching waits 0.3 to 0.4 s for it, once; the next one does not. Where
the number of channels changes in the middle of a channel, the sound was away for 20 to 30 ms.

A 4K picture at 50 pictures a second takes three of these cores to decode, and one in Full HD five to fit from HDR. With a graphics card only the second stays with the processor.

Since channels are written as they come (December 2026), a picture is made for the screen that lacks it and not before it reaches the disk. The same machine at load 10 to 40, a clip with grain, a provider that hands
over 15 s in the first 4, from its first byte to the first segment in the player's hands. *Best / middle / worst* of three runs of 40 s each, taken in turn with the version before. "Stood still" is how long
a player that begins with the first segment had nothing to play. "TV" takes the transport stream (`Caps.ts`).

| Channel and screen | First segment, before | now | Stood still, before | now | Processor, before | now |
|---|---|---|---|---|---|---|
| 720p59.94 H.264, AAC: browser | 333 / 333 / 336 ms | 333 / 336 / 336 ms | 0 | 0 | 1% | 1% |
| the same: TV | 334 / 334 / 335 ms | 180 / 182 / 186 ms | 0 | 0 | 1% | 1% |
| 1080i59.94 H.264, Dolby 5.1: browser | 1.31 / 1.31 / 1.54 s | 1.03 / 1.06 / 1.34 s | 0 / 0.1 / 1.2 s | 0 | 499 / 533 / 558% | 517 / 523 / 548% |
| the same: TV | 1.21 / 1.32 / 1.53 s | 206 / 206 / 209 ms | 0 / 0 / 0.9 s | 0 | 493 / 501 / 510% | 1 / 1 / 2% |
| 1080p50 HEVC, Dolby 5.1: browser without HEVC | 1.29 / 1.45 / 1.47 s | 0.82 / 0.93 / 1.14 s | 1.1 / 1.2 / 2.0 s | 0 | 471 / 489 / 505% | 460 / 474 / 479% |
| the same: TV | 297 / 297 / 312 ms | 129 / 130 / 135 ms | 0 | 0 | 2% | 1 / 1 / 2% |
| 720p50 H.264, MP2: browser | 288 / 289 / 289 ms | 290 / 291 / 340 ms | 0 | 0 | 11 / 12 / 13% | 14 / 15 / 15% |
| 1080i59.94: a browser joins a TV that has been watching | 448 / 526 / 652 ms | **1.37 / 1.42 / 1.67 s** | | | | |
| 1080i59.94: that browser goes back to where no browser has been | 182 / 187 / 212 ms | **1.06 / 1.22 / 1.37 s** | | | | |

The last two are the price: what was on the disk for browsers whoever watched is now made when one of them asks. What a browser has watched is kept for an hour, so going back in that waits for nothing. A graphics card
shortens it, a second connection never happens, and with nobody but the TV on the channel five cores have nothing to do.

`TALLYLAMP_MEASURE=3 go test -run TestMeasure -v -timeout 60m ./internal/live` is the ruler. It builds against the version before, too.

For a TV, and for a browser whose picture is made for it, the first piece of a channel is half a second long; a browser that gets the picture as it comes needs a key picture at the front of the next piece, so for it that
is so only when there are two a second. With a whole second, as before, the first segment of a channel that plays as it comes was there after 335 ms, with half after 181, with a quarter after 130. A picture
that has to be made was not earlier with a quarter (1.4 to 1.5 s) than with half (1.0 to 1.3 s), because a program starts for every piece, and a player that begins with a quarter of a second has nothing in hand when a packet is late.

Three public guides of the United States (62 MB packed, 660 MB unpacked, 5,562 channels, 737,000 programs) against a real list of 9,306 rows: fetched and
matched in 10 s, 7 s of it reading and matching, for 1,373 channels and 150,585 programs that stay in memory. The server's peak stayed at 613 MB, set earlier by
reading the films.

A list that is as large as one may be (an eighth of the server's memory, `catalog/read.go`) was read, sorted and saved on a machine of 4 GB without swap: 1,500,000 movies with a peak of
3.4 GB and 1.7 GB afterwards, 490,000 channels with 1.8 GB. One that is larger is refused, with a peak of 0.8 GB.

A guide takes 160 to 250 bytes of memory a program: 4 MB for the provider's (16,865 programs after the filler), 87 MB for all 563,000 of the largest public file
if every station in it were wanted. One that comes to more than 256 MB is refused. What has passed is kept beside it for catch-up, within the same limit.

First run (channels 0.7 s, everything 10.7 s), restart (1.1 to 1.4 s) and memory (579 MB at its peak) are from the build before and did not change.

With 10,000 channels and listings for each (`BenchmarkBigLineup`), a page of 40 rows of the guide over all of them takes 1.2 to 2.4 ms of processor time at p99 in
every order, and the rail 1.2 ms (load 55). A jump to a channel anywhere in that list (`/api/guide/place`, sorted by what a person watches) takes 1.1 ms (load 42). A copy of the guide (`/api/guide/sync`) for 400 of those channels by 24 hours, 9,765 programs, is 800 KB, 159 KB gzipped,
made in 24 ms; finding that nothing changed takes 13 ms (`BenchmarkGuideCopy`, load 60).

The same house after a third of its channels got another name, some a number or moved listings, with an order of 10,000 made by hand, cleaned group names and a locked group (`BenchmarkEditedLineup`, load 57): a page takes
1.9 to 2.9 ms of processor time at p99, the rail 1.0 ms, and a change is in the next answer after 92 ms, of which the search index is not a part (it follows within a second or two).

Tried and not kept: a layer of its own for every row of the guide (rows took a quarter longer), and dressing a poster that leaves the wall as the one that comes in (a third more script than making a new one).
Not the cause, although it looked like it: sorting games and shuffling shelves on every request is under a tenth of a millisecond together; reading places and writing JSON are the rest.

Loading the player library in parallel saves little where it is cached, as here; on a first visit or a weak screen it is the whole of its loading time. That was not measured.

A real television has to be measured before more is done for the weak column.
