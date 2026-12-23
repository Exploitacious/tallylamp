# Home Assistant and scripts

> Two routes for other programs of the house: one that says what is on, one that acts. What they answer is meant to stay as it is.

## A key

An adult makes one in Settings, Other programs. It is shown once; only its hash is kept. It can **look**, or **look and act**. Taking it back works at once. Signing a screen out leaves it alone; a new house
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
