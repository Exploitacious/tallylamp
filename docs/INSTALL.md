# Installing Tallylamp

> Docker, graphics cards, HTTPS, updating and backups. The short version is in the [README](../README.md#install).
> What Tallylamp protects and what it does not: [SECURITY.md](../SECURITY.md).

- [Docker Compose](#docker-compose)
- [Graphics card](#graphics-card)
- [What is in the files](#what-is-in-the-files)
- [HTTPS](#https)
- [Updating](#updating)
- [Backup and restore](#backup-and-restore)
- [When something is off](#when-something-is-off)

## Docker Compose

`deploy/compose.yml` runs one container with a read-only root file system, no added capabilities and an unprivileged
user (10001). It keeps two volumes: `data` (the database: people, favorites, places, settings and the server login) and
`media` (the live buffer, fetched movies and recordings).

```sh
git clone https://github.com/Exploitacious/tallylamp.git
cd tallylamp
cp .env.example deploy/.env      # optional: edit what you want to change
docker compose -f deploy/compose.yml up -d
docker compose -f deploy/compose.yml logs tallylamp
```

On the first visit, enter the setup token from the log. A new token is printed at every start until setup is done.

To keep the media on a bigger disk, replace the `media` volume with a folder that user 10001 can write:

```yaml
    volumes:
      - data:/data
      - /srv/tallylamp/media:/media
```

```sh
sudo install -d -o 10001 -g 10001 /srv/tallylamp/media
```

To set up without the screen, put the four setup values in `deploy/.env` (see [.env.example](../.env.example)), or give
the secrets as files with `TALLYLAMP_PASSWORD_FILE` and friends. What is set there wins at every start over what was saved in the
app, and Settings shows it as set on the server.

The image is for x86-64. `docker compose -f deploy/compose.yml up -d --build` builds it from the code in front of you.

## Graphics card

Only converting uses it: 1080i channels in a browser, HEVC for screens that cannot play it, old formats, HDR on a plain
screen and small copies for viewing away from home. Without a card the processor converts, and a 1080i channel in a
browser takes about five cores of a server from 2014.

Tallylamp uses VA-API, so Intel and AMD graphics work. Nvidia is not supported.

### Docker

Find the group that owns the render node, and put it in `deploy/.env`:

```sh
getent group render        # render:x:993:  means RENDER_GID=993
echo "RENDER_GID=993" >> deploy/.env
docker compose -f deploy/compose.yml -f deploy/compose.gpu.yml up -d
docker compose -f deploy/compose.yml logs tallylamp | grep encoders
```

`gpu=true` means conversions run on the card. With `gpu=false` they still run on the processor; check that
`/dev/dri/renderD128` exists on the host. Some older Intel chips only encode with Intel's non-free driver, which the
image does not carry.

### Unprivileged Proxmox container

Docker inside an unprivileged LXC container needs the render node passed through to the container first (Proxmox VE 8.2
or newer).

1. The container needs `nesting=1` and `keyctl=1` (Options, Features) to run Docker.
2. Inside the container, look up the render group: `getent group render`. If there is none, create it:
   `groupadd -r render`.
3. On the Proxmox host, add the device under Resources, Add, Device Passthrough: path `/dev/dri/renderD128`, GID the
   number from step 2. The same as one line in `/etc/pve/lxc/<id>.conf`, for GID 993:

   ```
   dev0: /dev/dri/renderD128,gid=993
   ```

4. Restart the container and check: `ls -l /dev/dri` shows `renderD128` owned by the `render` group.
5. In the container, follow the Docker steps above with `RENDER_GID` set to that number.

## What is in the files

A provider lists a movie several times, and the names do not always say what is in the file. Tallylamp shows the
picture, sound and size of a copy before anybody plays it, and picks by that. Where it knows them from is in Settings,
Connection, under "What is in the files":

- **Straight from the provider.** Behind Dispatcharr this needs the provider's own login in `deploy/.env`, and
  Dispatcharr's API key. It is only for questions: no stream is opened with it, and it is never shown or saved.

  ```sh
  TALLYLAMP_PROVIDER_URL=http://provider.example:8080
  TALLYLAMP_PROVIDER_USERNAME=...
  TALLYLAMP_PROVIDER_PASSWORD=...          # or TALLYLAMP_PROVIDER_PASSWORD_FILE
  TALLYLAMP_ENGINE_ADMIN_KEY=...           # or the same key in Settings, Connection
  ```

  The login needs all three of its lines. With only some of them Tallylamp starts all the same, leaves the login out and says in its log which is missing.

  The page says so once the provider has taken the login. **"The provider refused this login"** means what it says: correct
  the two lines above and start Tallylamp again. **"The provider didn't answer the last time it was asked"** passes by itself. Until
  then nothing new is known about a copy before it has been played.

- **One copy per movie, because the provider login is not set.** Asking Dispatcharr about a second copy makes it join
  the two and lose one ([why](DISPATCHARR.md#copies-of-a-film)). The other copies show what their label says until they
  have been played.
- **From this server, for every copy.** Any other Xtream server is simply asked.

The provider's login also says **when the subscription ends**, which Settings, Connection shows, and grown-ups hear of two
weeks and three days before. Dispatcharr's own logins cannot: they always say 90 days from now.

## Listening at night

Many files do not say which language is spoken in them. With "Learn more about movies and shows" on (Settings, Storage
and recording), and unless movies are never brought in ahead, the server listens to those at night, from one to seven,
when nobody watches: half a minute at two places of a movie, at four before it says that you cannot follow it, at most 80 movies a
night.
It also looks at the lower part of the picture for subtitles that are burned in. Whoever wants to watch gets the line at
once, and nothing that was fetched for it stays on the disk. Nothing leaves your house: the recognizers run on your server.

The image brings what it takes: `hear` (whisper.cpp with OpenAI's Whisper "base" model, about 60 MB) and tesseract.
It needs a processor with AVX2 (Intel Haswell or AMD Excavator, 2013 and later) or an ARM one of 64 bits, about 200 MB
of memory while it works, and a few seconds of two cores per place, at the lowest priority. Where it cannot, Settings
says why and everything else works as before.

Without the image, build `hear` from `hear/` and name the three programs:

```sh
cmake -S hear -B build -DWHISPER_SOURCE_DIR=/path/to/whisper.cpp && cmake --build build --target hear
TALLYLAMP_HEAR=$PWD/build/hear
TALLYLAMP_HEAR_MODEL=/path/to/ggml-base-q5_1.bin
TALLYLAMP_TESSERACT=/usr/bin/tesseract            # with its English data
```

## HTTPS

Put a reverse proxy in front, or let Tailscale serve it. Either way, tell Tallylamp two things in `deploy/.env`:

```sh
TALLYLAMP_PUBLIC_URL=https://tv.example.net
TALLYLAMP_TRUSTED_PROXIES=172.18.0.1     # where the proxy connects from, as Tallylamp sees it
```

The public URL lets it answer to that name. A trusted proxy is believed about who is asking, and that the connection was
encrypted: without it, every screen looks like the proxy, one person's wrong passwords slow everyone down, and the
sign-in cookie is not marked secure.

For a proxy on the same host, the address Tallylamp sees is the gateway of its Docker network:

```sh
docker network inspect tallylamp_default --format '{{(index .IPAM.Config 0).Gateway}}'
```

To stop screens from going around the proxy, publish the port only to the host itself: `TALLYLAMP_PORT=127.0.0.1:9292`.

### Caddy

```
tv.example.net {
	reverse_proxy 127.0.0.1:9292 {
		flush_interval -1
	}
}
```

`flush_interval -1` sends video and live updates on as they arrive instead of collecting them. Caddy gets a certificate
by itself for a name it can prove, which for a home name usually means a
[DNS challenge](https://caddyserver.com/docs/automatic-https#dns-challenge). `tls internal` also works if every device
in the house trusts Caddy's own certificate authority.

### nginx

```nginx
server {
    listen 443 ssl;
    server_name tv.example.net;
    ssl_certificate     /etc/nginx/tls/fullchain.pem;
    ssl_certificate_key /etc/nginx/tls/privkey.pem;

    client_max_body_size 64m;           # restoring an export

    location / {
        proxy_pass http://127.0.0.1:9292;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;            # video and live updates as they are sent
        proxy_request_buffering off;
        proxy_read_timeout 1h;          # a paused picture or an open page is not stuck
        proxy_send_timeout 1h;
    }
}
```

### Under a path

Set `TALLYLAMP_PUBLIC_URL=https://example.net/tv`, and pass the path through unchanged: in nginx use `location /tv/` with
the same settings (no path after `proxy_pass`), in Caddy `handle /tv* { ... }` around the `reverse_proxy`.

### Tailscale serve

With Tailscale on the host, one command gives it a trusted certificate and reaches it from your own devices anywhere:

```sh
tailscale serve --bg 9292
```

```sh
TALLYLAMP_PUBLIC_URL=https://machine.your-tailnet.ts.net
TALLYLAMP_TRUSTED_PROXIES=172.18.0.1     # the gateway, as above
```

Do not use `tailscale funnel`: that puts it on the internet.

Screens on the tailnet count as away from home, so large pictures are made smaller for them. To treat them as at home,
list the house networks yourself, your own included:

```sh
TALLYLAMP_HOUSE_NETS=192.168.0.0/16,10.0.0.0/8,100.64.0.0/10
```

## Updating

```sh
git pull
docker compose -f deploy/compose.yml pull
docker compose -f deploy/compose.yml up -d
```

(With your own build, use `up -d --build` instead of `pull` and `up`.) The database is brought up to date on start. Make
a backup first: an older version may not read a newer database. Open screens offer to reload once the server is back.

## Backup and restore

What matters is in the `data` volume. The live buffer and fetched movies can be fetched again; recordings live in
`media/keep`, so copy that too if you care about them.

Tallylamp also writes an export of everybody's choices to `data/export` every day and keeps two weeks of them. An export
holds profiles (with their PINs scrambled), favorites, lists, history, places and settings. It does not hold the house
password, the server login or any key. Settings, Data and about, downloads one and restores one.

### Restoring a backup

The file replaces the household and the server goes by it at once; nothing has to be started again.

- While something is being recorded the file is refused, with the recording's name. Stop the recording, or restore the backup when it ends.
- What plays on any screen ends, and writes nothing: places and history are the file's. Every screen asks who is watching.
- Devices stay signed in. For every profile the file still has, notifications stay on where they were on, API keys keep working, and wrong PINs stay counted (unless the file gives that profile another PIN). For a profile the file does not have, all of these go. None of them is in the file.
- Recordings are the file's list. A recording that the file does not have leaves the list, and what was recorded of it is not deleted: it is moved to `media/keep/aside`, is neither shown nor played, and comes back with a file that
  lists it. The same happens where a file from another server gives a number that is in use here to another recording. Delete that folder when you want the room.
- The file's rules about how long recordings stay (the household's number of days, and those of a series) apply at once, and delete what has had its time by them.

### Everything

The archive holds your server login. Keep it private.

```sh
docker compose -f deploy/compose.yml stop
docker run --rm -v tallylamp_data:/data:ro -v "$PWD":/backup debian:trixie-slim \
  tar -C /data -czf /backup/tallylamp-data.tar.gz .
docker compose -f deploy/compose.yml start
```

To restore, on this machine or a new one:

```sh
docker compose -f deploy/compose.yml down
docker volume rm tallylamp_data          # only if there is one you mean to replace
docker compose -f deploy/compose.yml create
docker run --rm -v tallylamp_data:/data -v "$PWD":/backup debian:trixie-slim \
  tar -C /data -xzf /backup/tallylamp-data.tar.gz
docker compose -f deploy/compose.yml up -d
```

### Only the choices, from the command line

```sh
docker compose -f deploy/compose.yml exec -T tallylamp tallylamp export > choices.json

docker compose -f deploy/compose.yml stop
docker compose -f deploy/compose.yml run --rm -T tallylamp import /dev/stdin < choices.json
docker compose -f deploy/compose.yml start
```

### A new house password

An adult changes it in Settings, under Screens, with the present one. When nobody remembers it:

```
docker compose -f deploy/compose.yml exec tallylamp tallylamp password
```

It asks for the new one, or reads it from standard input (`... exec -T tallylamp tallylamp password < file`), never from the command line. The server may be running. Screens that are signed
in stay so; remove the ones you do not know in Settings, under Screens. With `TALLYLAMP_PASSWORD` set, that is the password at every start, and it is changed there.

## When something is off

- **"Tallylamp doesn't answer to that address."** Reach it by IP address, a plain host name or a `.local` or `.home.arpa`
  name, or add your name with `TALLYLAMP_HOSTS` or `TALLYLAMP_PUBLIC_URL`.
- **Every button says the request came from another site.** The proxy is changing the host name. Pass it through, as in
  the examples above, or set `TALLYLAMP_PUBLIC_URL`.
- **The TV waits while a browser is watching.** Check the Dispatcharr settings in [DISPATCHARR.md](DISPATCHARR.md);
  Tallylamp's connection settings name the one that is missing.
- **Anything else.** Settings shows the house log. `TALLYLAMP_LOG_LEVEL=debug` says more; read it before you share it,
  because it can name addresses in your network.
