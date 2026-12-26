# Tallylamp

A house TV for an IPTV subscription that allows one stream at a time.

Tallylamp is one small server and one web app. It sits beside [Dispatcharr](https://github.com/Dispatcharr/Dispatcharr)
or any Xtream Codes server, and gives every phone, tablet, computer and TV browser in the house live TV, a guide, games,
movies, shows, search, recordings and resume. When two people want the one stream, it says who has it and what each of
you can do.

![Home: the channel that is on in the living room, what you were watching, and your channels](docs/shots/home-evening.webp)

Bring your own lawful subscription. Tallylamp contains no channels, playlists or provider, and recommends none.

## Two ideas

**Everything plays from the house.** No browser ever plays from the provider. The server brings a stream in once,
writes it to its own disk, and every screen plays from that disk. Live TV is a file that is still being written, so you
can pause it and go back. A movie is fetched ahead of whoever is watching it. A recording is a file you decided to keep.

**The line is short, visible and polite.** The one provider connection is "the line". A movie arrives faster than it
plays, so the line is free again long before the end. Screens that watch the same channel share it. When somebody else
has it, you get a sentence and choices, never a stream error, and the TV in the living room is never left hanging.

![The living room TV is watching a channel: watch it too, switch, or be told when the line is free](docs/shots/line-evening.webp)

## A tour

Every picture here is made from the demo provider that comes with the code. The channels, teams and movies are invented.

**Guide.** The channels you care about first, a day or a week at a glance, and what a program is without opening
anything. Record, remind or start over from the same place.

![The guide in the evening theme](docs/shots/guide-evening.webp)

![The guide in the daylight theme](docs/shots/guide-daylight.webp)

**Events.** Games and shows read from the provider's channel names, as a board by hour, with your teams first.

![Events: what is on now and what starts each hour](docs/shots/events-evening.webp)

**Tuning.** Opening a channel takes a few seconds with any provider. The test card shows which step it is on.

![The tuning card while the provider answers](docs/shots/tuning-evening.webp)

**Movies and shows.** One page per title with every copy the provider has, where you stopped, and whether it is already
in the house. Shows open on your next episode.

![A movie page with resume, copies and cast](docs/shots/title-evening.webp)

**Phones.** Add it to the home screen (needs [HTTPS](#https)) and it behaves like an app.

![Home, guide, events and a movie page on a phone, in both themes](docs/shots/phones.webp)

**Across the room.** A TV browser gets large type and works with arrows, OK and Back.

![Home in TV mode](docs/shots/tv-evening.webp)

**Daylight.** The same house in the light theme.

![Home in the daylight theme](docs/shots/home-daylight.webp)

Also in the box:

- Search over everything as you type: channels, programs, games, movies, shows and people, with typos forgiven.
- Shelves for each person: picks by what they watch and save, "More like this", "Not for me", and nothing they could
  not follow, in sound or subtitles. It is worked out in the house and nothing is sent anywhere.
- Favorites in your own order, lists, a watchlist, continue watching, next episode, and history.
- Rewind live TV, replay from the provider's archive where it has one, and record programs or whole series.
- Household profiles with PINs, a kid's profile that only reaches what is made for kids, and per-person languages.
- 4K, HDR and 5.1 go untouched to a screen that can use them, and are converted for one that can't. Every copy of a title
  says what is in it, and you choose what comes first.
- Subtitles and live captions, audio tracks, sleep timer, night sound, and one screen controlling another.
- Keyboard, remote and gamepad, everywhere.

## Try it without a subscription

With Docker and Git installed, this starts Tallylamp next to a synthetic provider that has one stream, invented
channels and generated video:

```sh
git clone https://github.com/Exploitacious/tallylamp.git
cd tallylamp
docker compose -f deploy/compose.demo.yml up -d --build
```

Open <http://localhost:9292> and sign in with the password `demo-house`. The first movie you play takes a little longer
while the demo makes its file. Remove it all with `docker compose -f deploy/compose.demo.yml down -v`.

## Install

You need a machine on your home network that is always on, with Docker (x86-64 Linux is what is built and tested), an
Xtream Codes login (Dispatcharr gives you one), and disk for what it keeps: by default up to 40 GB of live TV and 100 GB
of movies, plus your recordings.

```sh
git clone https://github.com/Exploitacious/tallylamp.git
cd tallylamp
docker compose -f deploy/compose.yml up -d
docker compose -f deploy/compose.yml logs tallylamp
```

The log shows a setup token. Open `http://<that machine's address>:9292`, enter the token, and follow four steps:

1. The address, user name and password of your server, then your name and a password for the house.
2. The languages and countries you watch.
3. Your city, so the right local stations come first.
4. A few favorite channels.

The first channels are there within seconds; a large catalog finishes in the background.

To build the image from the code you checked out instead of downloading it, add `--build`. Backups, updates, reverse
proxies, graphics cards and Proxmox are in [docs/INSTALL.md](docs/INSTALL.md).

## With Dispatcharr

To share one provider connection with a TV app such as TiviMate, set five things in Dispatcharr:

1. The provider account: Max Streams 1.
2. A user for Tallylamp with an XC password and Stream Limit 0.
3. A user for the TV app with an XC password and Stream Limit 1.
4. Settings, User Limits: Terminate on Limit Exceeded, Terminate Oldest and Ignore Same-Channel Connections, all on.
5. An API key of an admin user, so Tallylamp can see who is watching.

Then give Tallylamp its own user, the API key and the TV user's login, in setup or under Settings. With that, the TV
gets the line whenever it asks, within a few seconds. To see the real picture, sound and subtitles of every copy of a
movie, also set the provider's own login (`TALLYLAMP_PROVIDER_*`, below): asking Dispatcharr about each copy makes it
merge them. Why each setting matters, and what was measured, is in [docs/DISPATCHARR.md](docs/DISPATCHARR.md).

With another Xtream server everything works except seeing other apps on the line.

## A graphics card

Most live channels and movies play as they are. Converting is needed for pictures a screen cannot play (1080i in a browser,
HEVC on some screens, old AVI files, small copies for viewing away from home), and a graphics card does that with far less effort.
Intel and AMD work through VA-API; see [docs/INSTALL.md](docs/INSTALL.md#graphics-card).

## HTTPS

Use it, even at home. Without it your house password crosses the network as plain text, and browsers hold back things
the app uses: installing to the home screen, the instant reopen that works while the server restarts, and keeping the
screen awake. Put a reverse proxy in front, or use Tailscale: both are in [docs/INSTALL.md](docs/INSTALL.md#https).

## Away from home

Tallylamp is not made to face the internet. Do not forward a port to it. Join your home network with a VPN such as
Tailscale or WireGuard, then use it as you do at home. A screen outside the house gets a smaller copy when the picture
is larger than the upload limit set in settings (5 Mbps unless changed). See [SECURITY.md](SECURITY.md).

## Keyboard and remote

Press `?` anywhere for the list that applies to the page you are on.

| Keys | Does |
| --- | --- |
| `/` or `Ctrl K` | Search. Type `>` for commands such as `> sleep 45` |
| digits | Go to a channel number |
| `E`, `H`, `V` | Guide, who is watching what, bring the picture back |
| `Esc` or Back | Close what is open, or go back |
| `Space` or `K` | Play or pause |
| `J`, `L` | Back 10 seconds, ahead 30 |
| `Left`, `Right` | Back or ahead 5 seconds |
| `Up`, `Down` | Change channel, or volume in a movie |
| `G`, `Z` | Channel list over the picture, last channel |
| `M`, `F`, `P` | Mute, full screen, picture in picture |
| `C`, `A`, `Q` | Subtitles, audio, quality and copy |
| `B`, `R`, `N` | Star the channel, record or keep, next episode |
| `End`, `I` | Jump to live, what the picture really is |
| Guide: `N`, `T`, `F` | Now, tonight, filter channels |
| Guide: `Shift` and `Left` or `Right` | A day back or ahead |

A remote's play, rewind, channel and color buttons do what they say, and holding OK opens the menu. On a touch screen:
tap for controls, double tap a side to skip, pull down to make the picture small.

## Settings in the environment

Everything is optional. With nothing set, the first visit runs setup. Copy [.env.example](.env.example) to
`deploy/.env` for compose.

| Variable | Default | What it is |
| --- | --- | --- |
| `TALLYLAMP_PORT` | `9292` | Port on the host (compose only) |
| `TZ` | the host's | Time zone of the house |
| `TALLYLAMP_PUBLIC_URL` | unset | The address people type behind a proxy; a path in it sets the base path |
| `TALLYLAMP_HOSTS` | unset | Extra host names to answer to, comma separated |
| `TALLYLAMP_BASE_PATH` | `/` | Serve under a path such as `/tv/` |
| `TALLYLAMP_TRUSTED_PROXIES` | unset | Addresses or CIDRs whose `X-Forwarded-*` headers count |
| `TALLYLAMP_HOUSE_NETS` | private ranges | CIDRs that count as inside the house |
| `TALLYLAMP_GPU` | first found | Render node such as `/dev/dri/renderD128`, or `none` |
| `RENDER_GID` | unset | Group of the render node, for `compose.gpu.yml` |
| `TALLYLAMP_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `TALLYLAMP_HEAR`, `TALLYLAMP_HEAR_MODEL`, `TALLYLAMP_TESSERACT` | set in the image | What movies whose files name no language are [listened to](docs/INSTALL.md#listening-at-night) with |
| `TALLYLAMP_PASSWORD` | unset | House password, for setup without the screen |
| `TALLYLAMP_PROFILE` | `Home` | First adult's name, for setup without the screen |
| `TALLYLAMP_SOURCE_URL` | unset | Server address, such as `http://dispatcharr:9191` |
| `TALLYLAMP_SOURCE_USERNAME`, `TALLYLAMP_SOURCE_PASSWORD` | unset | Tallylamp's login there |
| `TALLYLAMP_ENGINE_ADMIN_URL`, `TALLYLAMP_ENGINE_ADMIN_KEY` | unset | Dispatcharr's admin API |
| `TALLYLAMP_TV_USERNAME`, `TALLYLAMP_TV_PASSWORD` | unset | The TV app's login, so the TV always wins |
| `TALLYLAMP_PROVIDER_URL`, `TALLYLAMP_PROVIDER_USERNAME`, `TALLYLAMP_PROVIDER_PASSWORD` | unset | Behind Dispatcharr: the provider's own login, to know what is in every copy of a movie ([why](docs/INSTALL.md#what-is-in-the-files)) and when the subscription ends |
| `TALLYLAMP_LISTEN` | `:9292` | Address to listen on (without compose) |
| `TALLYLAMP_DATA`, `TALLYLAMP_MEDIA` | `/data`, `/media` in the image | Database, and the house copies |
| `TALLYLAMP_APP_DIR` | `app` in the data directory | A `tallylamp.apk` put here is offered to TV screens as the app |

Setup without the screen needs `TALLYLAMP_PASSWORD`, `TALLYLAMP_SOURCE_URL`, `TALLYLAMP_SOURCE_USERNAME` and
`TALLYLAMP_SOURCE_PASSWORD` together. Each secret can come from a file instead, as `TALLYLAMP_PASSWORD_FILE` and so on.
What is set here wins at every start over what was saved in the app, and Settings shows it as set on the server.

## Questions

**Is this legal?** Tallylamp is a player for a service you pay for. Use it only with a subscription you are entitled to
use. It ships no content and names no provider.

**Can two people watch different channels?** Not from a one-stream subscription. Both can watch the same channel, and
anything already in the house (the current channel's past hours, a fetched movie, a recording) plays on any number of
screens at once.

**Does it need Dispatcharr?** No, any Xtream Codes server works. Dispatcharr adds seeing who else is watching and
leaving the TV in charge. M3U playlists alone are not read; Dispatcharr turns one into an Xtream server.

**Which browsers?** It is developed and tested in Google Chrome at desktop, tablet and phone sizes. Safari on iPhone and
iPad, and TV browsers, are built for but not yet verified on the real devices.

**How heavy is it?** About 600 MB of memory with a very large catalog (9,000 channels, 200,000 titles), less with a
smaller one.

## Next to other projects

Other software does parts of this well. TiviMate on an Android TV is a better television app than any web page, and
Tallylamp is made to live beside it, not replace it. Jellyfin is a media server for files you own, with live TV added.
IPTVnator plays playlists on a computer. Zapp is another web front end for Dispatcharr, with multiview and recording,
worth a look if your provider allows several streams. Tallylamp is for the house with one: everything plays from its own
disk, and it always says who has the line.

## Credits and licenses

The typeface is [Archivo](https://github.com/Omnibus-Type/Archivo) by Omnibus-Type (SIL Open Font License 1.1). Live and
movie playback use [hls.js](https://github.com/video-dev/hls.js) (Apache-2.0). The web app is built with Svelte (MIT),
the server in Go with SQLite, and conversion is done by ffmpeg. Every license is in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

To change Tallylamp, start with [CONTRIBUTING.md](CONTRIBUTING.md). To report a security problem, see
[SECURITY.md](SECURITY.md).

Tallylamp itself is under the [MIT License](LICENSE).
