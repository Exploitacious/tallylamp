# Home Assistant and scripts

> Two routes for other programs of the house: one that says what is on, one that acts. What they answer is meant to stay as it is.

## A key

An adult makes one in Settings, Integrations. It is shown once; only its hash is kept. It has **Read only** or **Read and control** access. Revoking it works at once. Signing a screen out leaves it alone; a new house
password with "Sign all other screens out" takes every key back. A key opens the two routes on
this page and nothing else, sees what the adult who made it may see, and may ask 120 times a minute.

Send it with every request: `Authorization: Bearer lamp_...`

## What is on

`GET /api/state`

```json
{
  "line": "busy",
  "say": "Living room TV: Otter Lane S1 E1",
  "on": { "key": "s:otter-lane-2012/1/1", "kind": "episode", "title": "Otter Lane", "sub": "S1 E1, Pilot" },
  "where": "Living room TV",
  "since": 1798040732,
  "recording": false,
  "next": { "title": "Quiz Night", "channel": "Beacon", "start": 1798066800, "stop": 1798068600 },
  "screens": [{ "id": "x1", "name": "Kitchen iPad", "online": true, "playing": null }]
}
```

`line` is `free`, `busy` or `unknown` (Tallylamp can't see other apps right now; that is not the same as free). `on` and `next` are `null` when there is nothing. On a channel, `program`
is what the guide says and `stop` when it ends. `who` has the names of the people watching here. Times are unix seconds.

## Do something

`POST /api/do` with JSON, and a key that may act.

| `do` | With | What happens |
|---|---|---|
| `play` | `screen` (its name or id), and `key` or `find` ("CNN", "Otter Lane"); `start` for a moment that has passed | It plays there. The screen has to be open. When somebody else has the line, the question appears on that screen: a program never takes the line from anybody |
| `pause`, `stop` | `screen` | The same as pressing it there |
| `record` | `key` or `find`, a channel; `start`, `stop` and `title`, or none of them for the program that is on now | It is recorded |

It answers 204, or the recording. 404 `no_screen` and `not_found` say that nothing has that name, 409 `screen_offline` that the screen is closed, 403 `read_only` that the key can only look, 429
that it asks too often.

## Home Assistant

```yaml
# secrets.yaml
tallylamp: "Bearer lamp_..."
```

```yaml
# configuration.yaml
rest:
  - resource: http://192.168.1.10:9292/api/state
    headers:
      Authorization: !secret tallylamp
    scan_interval: 15
    sensor:
      - name: TV line
        value_template: "{{ value_json.line }}"
        json_attributes: [say, where, who, since, recording, screens]
      - name: On TV
        value_template: "{{ value_json.on.title if value_json.on else 'Nothing' }}"
      - name: Next recording
        value_template: "{{ value_json.next.title if value_json.next else 'None' }}"

rest_command:
  tallylamp:
    url: http://192.168.1.10:9292/api/do
    method: post
    headers:
      Authorization: !secret tallylamp
    content_type: application/json
    payload: >-
      {{ {'do': do, 'screen': screen | default(''), 'find': find | default('')} | to_json }}
```

Dim the lights when a movie starts in the living room, or put the news on in the kitchen at seven:

```yaml
automation:
  - alias: Morning news
    triggers:
      - trigger: time
        at: "07:00:00"
    actions:
      - action: rest_command.tallylamp
        data:
          do: play
          screen: Kitchen iPad
          find: CNN
```

From a shell:

```sh
curl -s -H "Authorization: Bearer $KEY" http://192.168.1.10:9292/api/state
curl -s -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{"do":"stop","screen":"Kitchen iPad"}' http://192.168.1.10:9292/api/do
```

---

# Services on the internet

Two services can be added under Settings, Online services. Both are off until a grown-up enters the house's own key, both are
reached only over HTTPS on the public internet (`internal/netguard`), every request has a time and a size limit, waits when the
service says to, and names the program as `Tallylamp v{version}`. Keys, passwords, client secrets and tokens stay on the server:
no screen is sent them, and no log or export holds them. Settings, Online services shows grown-ups the OpenSubtitles user name and
the Trakt client ID again, so that they can see what was entered; no export holds either.

## OpenSubtitles

Subtitles for films and episodes, from opensubtitles.com.

**Set up.** Make an account at opensubtitles.com, create an API key there (Profile, API consumers), and enter the key, the user
name and the password in Settings, Online services. Downloads count against that account's number for the day (20 for a plain
account, more for a paying one); without the login the house has 5 a day. Searching costs nothing.

**What leaves the house**, only when somebody searches or, if a grown-up turned that on, when a grown-up starts a film or episode
that has none in their language (never one they watch privately): the title's TMDB number (or its name and year), season and episode, the languages asked for,
and a hash made from the ends of the file when it is in the house. Plus the key, the login, and your public address. Nothing
about who watches.

**What is kept.** A fetched file is stored beside the title on your server and offered to your screens. Nothing is fetched that
nobody asked for, and nothing is fetched twice. Their terms ask for the credit "Subtitles provided by OpenSubtitles.com" where
they are searched, which the app shows.

**Their rule about keys.** OpenSubtitles asks that an application use one key of its own and not have each user make one
([terms for integrators](https://opensubtitles.stoplight.io/docs/opensubtitles-api/f43c0749230b3-terms-of-use-for-integrators)).
Tallylamp is not registered there yet, so a house uses a key it made for its own server.

## Trakt

What somebody watched, kept in their account at trakt.tv, and what they watched elsewhere, ticked here.

**Set up, once for the house.** At Trakt, create an app (app.trakt.tv/settings/apps/api/new; Trakt asks for a verified GitHub
account for that), copy its client ID into Settings, Online services (and its secret, if Trakt gave it one: new apps have none),
and invite the other people of the house to the app at Trakt, or ask Trakt for production access. **Then each grown-up** opens
Settings, Trakt, presses Connect and types the code at Trakt.

**What goes to Trakt:** a film or episode a grown-up finished (by the rule that ticks it here), as its TMDB number, season,
episode and the time; and, only if they turn it on, what plays now and how far. Never a live channel, a game, a recording,
a title for adults, anything watched privately, or anything of a child's profile. A title without a TMDB number is not sent. What Trakt already has is not
sent again, and what can't be sent waits, over a restart too. What Trakt answers that it does not know waits on its own, holding
nothing else up: it is sent again once a day for seven days, then left out. The Trakt page says how many there are.

**What comes from Trakt:** what they watched (ticks only: nothing here is unticked, no place here is overwritten, and a tick
taken off here stays off) and, if they turn it on, their watchlist, added to the one here.

**Disconnect** takes the token back at Trakt and leaves both sides as they are. Connecting again with the same account changes only
the sign-in. Connecting another one (or one that gives no name) disconnects the old one first: what waited for it is not sent to
the new one, and the two choices start off again. Tallylamp uses Trakt but is not endorsed or
certified by Trakt.

## For testing

`TALLYLAMP_OPENSUBTITLES_URL` and `TALLYLAMP_TRAKT_URL` point the server at a stand-in (`cmd/fakepanel` has both). The address
given is trusted wherever it leads, and it gets the keys: leave them unset anywhere real.

`TALLYLAMP_LENGTHS="Name=2;Other Name=144-190"` says how many minutes films of these names run, and takes the place of the table
that comes with Tallylamp: films that are not named have no length then. It is for `cmd/fakepanel`, whose films are invented, run a
few minutes and share a name with a real one here and there. Its two that show another movie under a film's name are The Tin
Meridian and Small Hours in Vell, both 2 minutes (`scripts/dev.sh` says so to the server).
