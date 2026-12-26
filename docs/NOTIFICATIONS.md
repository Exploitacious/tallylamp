# Notifications when Tallylamp is closed

> What a screen can be told while the app is closed on it, how that travels, and what is in it.

## What it is

"Remind me" and "Tell me when it's free" show a message while Tallylamp is open. A screen can also ask to be told when it is closed: the message after "Remind me" offers it, and the
switch is in Settings, This screen. It is off until somebody presses it, and the browser asks once more by itself.

- Reminders go to every closed screen of that person that asked for it. "Tell me when it's free" and "Tell me when it's here" go to the screen where it was asked.
- "The TV subscription ends in 14 days" (and again three days before) goes to every grown-up's closed screen that asked for it.
- "*Jeopardy* records at 7:00 but the living room TV has the line." goes to every grown-up's closed screen that asked for it. Whoever opens Tallylamp before the start finds the question there.
- A press on the message opens the channel, the game or the film.
- Kids' screens get none, and neither does a shared screen while a kid is on it.
- One screen gets 12 an hour and 40 a day at most.

## What it needs

- **An address that begins with https** (or `localhost`). Browsers offer neither notifications nor a service worker over plain http.
- **The internet**, at the house and on the screen: the message goes through a server of whoever makes the browser. If the house has none, nothing arrives and nothing else suffers.
- **iPhone and iPad**: iOS 16.4 or later, with Tallylamp on the Home Screen and opened from there.
- Chrome, Edge and Firefox on computers and Android: nothing more.

## What leaves the house

Web Push works for every browser in the same way: the browser gives the house an address at its maker's push service (Google for Chrome, Mozilla for Firefox, Apple for Safari,
Microsoft for Edge on Windows), and the house sends the message there.

| Who | Sees |
|---|---|
| The push service | that this house told this browser something, when, and from which internet address; the house's public key; the address of this project's page as a contact |
| The push service cannot see | what it says. The message is encrypted for that one browser (RFC 8291), and every one is made the same length |
| The message itself | a title ("Devils at Rangers"), a short line ("Starts in 5 min"), and which page to open. No names of people, no address, no picture |

The house's key pair is made on the first start and stays in its database; browsers accept messages from nobody else (VAPID, RFC 8292). The code is `internal/push`, with the standard library's cryptography
and no other. Because the address comes from a browser, Tallylamp writes to the push services listed there and to nothing else.

When a screen signs out, or the browser takes its permission back, its address is forgotten.
