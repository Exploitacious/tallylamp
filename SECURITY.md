# Security

> What Tallylamp protects, how, and what it does not. It is written from the code; where the two disagree, that is a bug.
> Structure: [ARCHITECTURE.md](ARCHITECTURE.md).

**Tallylamp is made for a home network. It is not made to face the internet.** Do not forward a port to it, and do not
publish it with a tunnel such as Tailscale Funnel. To use it away from home, join your network with a VPN.

## Reporting a problem

Report a vulnerability privately with GitHub's "Report a vulnerability" button under the repository's Security tab, not
in a public issue. Say what you did, what happened and which version. Leave out your provider's name, address and login;
they are never needed.

Fixes go into the latest release.

## Who it is built to stand against

A guest on the home network, a child, a lost or compromised device, a provider whose data is hostile, a web page that
tries to reach your server through a family member's browser, and somebody who read this public code looking for
mistakes.

## Signing in

- One **house password** (8 characters or more) signs a screen in. It is stored as an argon2id hash.
- Guessing is slowed per address (per /64 for IPv6): five free tries, then a wait that doubles up to 15 minutes, one try
  at a time.
- Until setup is done, it needs a 12-character **setup token** that the server prints at start. With setup from the
  environment there is no setup screen.
- A TV can sign in with a **pairing code** instead: it shows six letters, an adult approves them on a signed-in screen.
  Codes last five minutes. Three can wait per address (per /64 for IPv6) and thirty in all; when all are taken, the
  address that holds most gives one up for a new one. A guest with dozens of addresses, or in the same IPv6 network, can
  still keep others from getting a code while they go on; the house password works all the same.
- A **session** is a random token in a cookie that scripts cannot read (`HttpOnly`, `SameSite=Lax`, and `Secure` when the
  request came over HTTPS). The server keeps only a hash of it. It lasts a year from last use. An adult can remove any
  screen under Settings; removing it or signing out also ends what it was playing.
- An adult **changes the house password** in Settings, with the present one, and says whether the other screens stay
  signed in. Signing them out also takes back every key of another program. A forgotten one is replaced on the server
  (`tallylamp password`, from standard input), which signs nobody out and leaves keys alone.
- A **key for another program** is not a session. An adult makes it; it opens two routes from any machine that reaches the
  server ([docs/INTEGRATIONS.md](docs/INTEGRATIONS.md)). It goes on working when the screen it was made on is signed out
  or removed, so after a lost device look under Settings, Other programs: every key is there, with its last use and a
  button that takes it back.
- A machine of the house that passes requests on without being in `TALLYLAMP_TRUSTED_PROXIES` is named in the log once:
  behind it everybody shares one address, and one person's mistyped password would slow down all.

## People and children

- Every screen picks a profile. **PINs** are 4 to 8 digits, hashed with argon2id; five wrong tries lock a profile's PIN
  on that screen, for 15 minutes at first and longer each time, up to a day. Other screens go on working.
- Whoever knows the house password can make new screens without end, so all the screens where a profile's PIN was never
  right share ten wrong tries at it, then the same growing wait. Signing out, removing the screen or restarting the server
  does not bring tries back. A week without a wrong one does, and a right PIN takes back the typos just before it. That is
  some 70 guesses at one PIN on the first day and about ten a day after it. **A grown-up's new screen waits with the
  rest,** because nothing tells the two apart. The screens where the PIN was right notice nothing, and saving a PIN on any
  grown-up's screen (Settings, People) ends the wait. A new PIN was right nowhere yet.
- On a kid's screen any adult's PIN opens a profile that has none. A wrong one there counts for every adult whose PIN was
  never right on it.
- While there is a child's profile or a child's screen, every adult profile has a PIN.
- A screen is personal, shared or a kid's. A shared screen asks for a PIN before a profile that has one, a kid's screen
  asks before any change, and leaving a kid's profile for an adult one always asks. **A personal screen does not ask:**
  whoever holds it is that person.
- One table says who may call each route (`internal/api/policy.go`); a test walks all of it. A kid's profile reaches
  only kids' channels and family titles (or, if an adult widens it, everything not marked adult) on every browse, search
  and play request. It cannot stop or take over another app's stream, cannot change the house, and drives only its own
  and other children's screens. What was kept for a screen to hear when it reconnects is not told to the next person on it.

This keeps a child out of the grown-ups' things. It is not a filter for a determined teenager: the sorting comes from the
provider's own categories and names, and what a kids' channel shows at night is judged by its listings.

## Requests

- **Host names.** The server answers to private, loopback, link-local and tailnet addresses, to plain host names, to
  names under `.local`, `.lan`, `.home.arpa`, `.internal` and `.localhost`, and to names you list. This stops a web page
  from reaching it through a name it controls (DNS rebinding).
- **Cross-site requests.** Anything that changes something must come with the `Origin` of the address it was sent to (or
  of the public URL), or be marked same-origin by the browser, and a body must be JSON.
- **Headers.** A content policy that runs only the app's own scripts and loads nothing from elsewhere, no framing, no
  referrer, no content sniffing.
- **Forwarded headers** are believed only from the proxies you list. Without that list, do not rely on addresses behind a
  proxy.
- Request bodies are limited (64 KB, or 64 MB for an import) and timed. Errors answer with a sentence; internal detail
  stays in the log.

## The TV app

`GET /api/app/tallylamp.apk` gives the file that somebody with access to the server copied into the app folder, to anybody on an allowed address, signed in or
not: a new screen needs the app before it can sign in. It holds nothing of the house. No route writes it; whoever can write that folder decides what the
screens are offered, and Android installs an update only when it is signed with the same key as the app that is there.

## Video addresses

Playing something gives that screen an address under `/m/` holding a 192-bit random token. **The token is the only
permission:** it works without the cookie, so that a TV or AirPlay can fetch it. It dies when that playback ends, after
30 seconds without a beat or a request, when the screen signs out or is removed, and after four hours with nobody
touching the player unless somebody answers "Still watching?" (a person or a screen can choose 1 to 8 hours, or never,
which leaves the other limits). Anybody who learns the address while it lives can watch
that playback. Over plain HTTP, somebody listening on the network can learn it.

## The provider's data

Everything from the server you connect to is treated as hostile.

- Names and descriptions are shown as text, never as HTML. Links are limited to YouTube trailers.
- None of it is put into a program's arguments. Requests to your server are built from numeric ids and a checked file
  extension.
- XML, JSON, transport streams, MKV and MP4 are read by bounded parsers in Go, which is memory safe. What a file says about
  itself is checked before anything is made of it: all tracks of a movie together have one limit, only the picture and
  the sound somebody listens to are unfolded, and no piece of a movie takes more than 256 MB.
- A guide, the provider's or an added one, is held to 256 MB of memory for everything in it, three times what every
  station of the United States takes for a week. One that needs more is not used, and the listings that were there stay.
- A list ends at 500,000 channels, 2.5 million movies and shows, 3 GB unpacked, a single row of more than a megabyte, or
  an eighth of the server's memory (1.5 GB at most), because making a catalog of it takes several times that. Then nothing
  of it is used, the lists that were there stay, and the page of the connection says so.
- **The disk.** A movie somebody watches may be larger than the budget for movies, and comes in only as it is watched when the
  disk has no room for all of it. Movies stop 1.5 GB before the disk is full, which stays for live television, recordings
  and the database, and the screen says that this is why. No other movie is deleted for one that would not fit even then.
- **Where the provider sends us.** An engine or a provider may answer with a redirect, for lists, streams and movies. It is
  followed to public servers, on any port, and from the engine to itself, as Dispatcharr does with every movie. It is never
  followed to anything else in the house, to another port of the engine's machine or to the server's own loopback. The
  check is made on the address that is really connected to.
- **An address you type** may be in the house. Whether it is, is found out at the first connection and kept, over restarts
  too: a public name that points into your network later (DNS rebinding) is refused, and Settings says so. If the engine
  really moved there, save its address again. The same rule holds for artwork and for added guides.
- **Artwork** is fetched only by an id the server registered itself, never from a URL a browser sends. The server checks
  the address it actually connects to, on every redirect, and refuses anything that is not public, except the engine's
  own address. No cookies, no referrer, 10 MB and 25 megapixels at most; only JPEG, PNG, GIF and WebP, decoded
  and encoded again before a browser sees it.

### ffmpeg

ffmpeg converts what a screen cannot play. It gets fixed argument lists with nothing from a provider or a person in them,
a near-empty environment and its own process group, and it dies with the server. Live pictures and sound reach it through
pipes; a film it converts or inspects is read from a loopback address with a random token. Its protocols are limited to
pipes, or to HTTP on that loopback, and the formats it may open are listed.

The same holds for what the house listens and looks with at night: `hear` (whisper.cpp) and tesseract get only what ffmpeg made of a film, decoded sound and gray pictures, on their standard input, run in their
own process group at the lowest priority, and are ended when they take too long or write too much. Their version and the model are pinned and checked by sha256 when the image is built.

**It is not sandboxed beyond that.** It runs as the same user as the server, so it can read the database, including your
server login, and it can reach the network. A flaw in one of its decoders, fed by a hostile stream, would be serious.
The container is the wall around it: a non-root user, a read-only root file system, no capabilities and no new
privileges. Keep the image up to date. With a graphics card passed in, the card's driver is in reach too.

## What is stored, and where

| What | Where | Protection |
| --- | --- | --- |
| Server address, login, admin key, TV login | `data/tallylamp.db` | **Plain text**, file readable by its owner only |
| Key that signs messages to closed screens | the same | **Plain text**, in no export |
| House password, PINs | the same | argon2id hashes |
| Sessions | the same | SHA-256 of the token |
| People, favorites, places, history | the same | none beyond the file |
| Daily export of choices | `data/export/` | readable by its owner only; holds PIN hashes, not the password, logins or keys |

A four-digit PIN hash can be guessed offline by anyone who gets an export or the database, so treat both as private.
Secrets given as environment variables can be read with `docker inspect`; `TALLYLAMP_..._FILE` avoids that.

Each browser keeps its own copy of the last pages it showed, so the app opens at once. The app shows it only to whom it
belongs, but somebody who opens the browser's developer tools can read all of it:

- **A child takes the screen:** the same as when it signs out, below.
- **Another adult takes the screen:** the answers kept for the one before go. Their last searches, the voices and subtitles
  they chose, where they were in that tab, and the pictures that were shown stay until the screen signs out.
- **The screen signs out:** everything that names a title goes, and the pictures the app kept. The browser's own cache may
  still hold pictures; only the browser can empty it.
- **The screen was removed from another one:** the same, as soon as it reaches the server again. A device that never does
  keeps its copy.

## What the logs hold

At the normal level: what started and stopped, route names (not addresses, keys or search words), source numbers such as
`live:4446`, and reasons in fixed words. No passwords, logins or provider URLs. Errors from the network are reduced to
words before they are logged, because an Xtream URL carries the password in it. `debug` can also name addresses in your
network and repeat what ffmpeg printed; read it before you share it. The setup token is printed, on purpose, until setup
is done. The house log inside the app says who watched what, and when. Only adults can open it, children are "Kids" in it, and it
goes back 30 days.

## What leaves the house

- Requests to the server you connect to. The Xtream protocol puts your user name and password in the URL: over `http`
  that is readable on the way, so keep that server at home or use `https`.
- With the provider's own login set (`TALLYLAMP_PROVIDER_*`): questions to the provider about what is in its files.
- Artwork fetched from the public hosts the provider's lists name. Those hosts see your public address.
- Program guides, when an adult adds one: fetched from its address a few times a day.
- Messages to screens that are closed, when somebody turns them on: they go through the browser maker's push service (Google,
  Mozilla, Apple or Microsoft), which sees when and to which browser, but cannot read them.
- A trailer link, when somebody presses it.
- OpenSubtitles (`api.opensubtitles.com` and the download links it gives), only when a grown-up enters the house's key: see
  [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md#opensubtitles).
- Trakt (`api.trakt.tv`, `auth.trakt.tv`), only when a grown-up enters the house's app and a person connects their account:
  see [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md#trakt).

The keys, logins and tokens of those two are kept in the database, never logged and in no export. Keys, passwords, client secrets
and tokens are never sent to a screen; the OpenSubtitles user name and the Trakt client ID are shown to grown-ups on the settings page.

A proxy that is set in the environment (`HTTP_PROXY`) is not used for any of these but the first: it would connect where
these rules can't be checked. To send that traffic through a VPN, give the container the VPN's network.

Nothing else: no telemetry, no update check, no fonts or scripts from elsewhere.

## What it does not protect against

- Exposure to the internet. There is one shared password and no second factor.
- Somebody who listens on your network, if you use plain HTTP.
- Somebody with access to the machine, its volumes, its backups or Docker itself.
- An adult in the house: an adult profile can point the server at any address, stop anybody's stream and see the house
  log.
- A server or provider you connect to. It sees what you play.
