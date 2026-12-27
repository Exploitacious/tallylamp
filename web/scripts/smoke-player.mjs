// The player, used the way people use it: keys, a mouse, fingers, a remote, and everything that can go wrong. Part of `npm run smoke`.
export const playerParts = ({ open, until, ok, wait }) => {
  const CHANNEL = 'c:us:terra'; // keeps the past
  const PLAIN = 'c:us:meridian-news';
  const read = (page) =>
    page.evaluate(() => {
      const v = document.querySelector('video');
      const s = document.querySelector('.scrub');
      return {
        at: v.currentTime,
        paused: v.paused,
        muted: v.muted,
        volume: v.volume,
        rate: v.playbackRate,
        shown: v.getVideoPlaybackQuality().totalVideoFrames,
        fit: getComputedStyle(v).objectFit,
        now: Number(s?.getAttribute('aria-valuenow')),
        max: Number(s?.getAttribute('aria-valuemax')),
        text: s?.getAttribute('aria-valuetext'),
        key: decodeURIComponent(location.pathname.replace(/^\/watch\//, '')),
      };
    });
  const kit = async (frame, room, opts) => {
    const d = await open(frame, room, opts);
    const { page } = d;
    d.at = (path, mock = '') => page.goto(`${d.base}${path}?room=${room}${mock ? `&mock=${mock}` : ''}`);
    d.read = () => read(page);
    d.tell = (q) => page.evaluate((q) => fetch(`/__mock?${q}`, { method: 'POST' }).then(() => 0), q);
    d.picture = (what = 'a picture', ms = 9000) =>
      until(
        what,
        async () => {
          const v = await d.read().catch(() => undefined);
          return v && !v.paused && v.shown > 3 && (await page.locator('.tuning').count()) === 0 && v;
        },
        ms,
      );
    d.controls = async () => (await page.locator('header.top:not(.gone)').count()) > 0;
    d.film = () =>
      page.evaluate(async () =>
        (await (await fetch('/api/library')).json()).continue.map((c) => c.key).find((k) => k.startsWith('m:')),
      );
    d.episode = () =>
      page.evaluate(async () =>
        (await (await fetch('/api/library')).json()).continue.map((c) => c.key).find((k) => k.startsWith('s:')),
      );
    return d;
  };

  return {
    /** Live: back on the reel, the way to live, further than the reel, surfing, numbers, the last channel, the list. */
    async live() {
      const d = await kit('desktop', 'pl-live');
      const { page, press } = d;
      await d.at(`/watch/${CHANNEL}`, 'line:free,tune:300');
      await d.picture();
      await wait(1500);
      const edge = await d.read();
      ok('it starts at live', edge.max - edge.now < 16 && /live/.test(edge.text), edge);
      await press('j', 'j', 'j');
      await until('30 s back', async () => {
        const v = await d.read();
        return Math.abs(v.max - v.now - 30 - (edge.max - edge.now)) < 5 && !v.paused;
      });
      ok('the way to live says how far', await page.getByRole('button', { name: /^Live, 0:[34]\d ahead$/ }).count());
      await press('End');
      await until('live again', async () => /live/.test((await d.read()).text));
      await press('k');
      await wait(2600);
      ok('a pause stays paused while live goes on', (await d.read()).paused);
      await press('k');
      await until('it goes on from there', async () => !(await d.read()).paused);

      // Captions that travel in the picture: found while it plays, drawn by us.
      await page.keyboard.press('c');
      await until('captions are listed', () => page.getByRole('radio', { name: 'Captions' }).count(), 15_000);
      await page.getByRole('radio', { name: 'Captions' }).click();
      await page.getByRole('radio', { name: 'Large', exact: true }).click();
      await until('captions', () => page.locator('.subs p').count(), 15_000);
      ok(
        'in reading order',
        /listening|coast|ship|knows|waves|light|her/.test(await page.locator('.subs').innerText()),
      );
      await page.getByRole('radio', { name: 'Off' }).click();
      await page.keyboard.press('Escape');

      // Before the reel: the provider's archive, with an end of its own, and the way back.
      await page.mouse.move(500, 300);
      await page.mouse.move(520, 320);
      await until('the controls', d.controls);
      await wait(250);
      const bar = await page.locator('.scrub').boundingBox();
      await page.mouse.move(bar.x + 210, bar.y + bar.height / 2);
      ok('the bar names the program under the pointer', (await page.locator('.peek').innerText()).length > 6);
      await page.getByRole('button', { name: /from (the )?beginning$/ }).click();
      await d.picture('the program from its start');
      await until('at its start', async () => {
        const v = await d.read();
        return v.max - v.now > 300;
      });
      await page.getByRole('button', { name: /^(Live, .* ahead|Watch live)$/ }).click();
      await until('back at live', async () => /live/.test((await d.read()).text ?? ''), 9000);

      // Surfing: the name at once, one tune, the picture dimmed instead of the card.
      await wait(1600);
      const asked = [];
      page.on('request', (r) => r.url().endsWith('/api/play') && asked.push(r.postDataJSON().target.key));
      await page.keyboard.press('ArrowUp');
      await page.keyboard.press('ArrowUp');
      await page.keyboard.press('ArrowUp');
      ok('the name is there at once', (await page.locator('.banner').count()) === 1);
      ok('and the card is not', (await page.locator('.tuning').count()) === 0);
      await wait(700);
      ok('three presses are one tune', asked.length === 1, asked);
      await d.picture('the surfed channel');
      ok('the address follows', (await d.read()).key === asked[0], [await d.read(), asked]);
      await page.getByRole('button', { name: /^Back to / }).click();
      await d.picture('the last channel');
      await until('it is the first one', async () => (await d.read()).key === CHANNEL);

      await page.keyboard.press('1');
      await page.keyboard.press('2');
      await until('matches', () => page.locator('.numbers li').count());
      await page.keyboard.press('Enter');
      await until('channel 12', async () => (await d.read()).key === PLAIN);
      await d.picture('its picture');

      await page.keyboard.press('g');
      await until('the list', () => page.locator('.strip [aria-current=true]').count());
      const before = asked.length;
      await press('ArrowDown', 'ArrowDown', 'ArrowDown');
      ok('moving through the list tunes nothing', asked.length === before);
      await page.keyboard.type('noir');
      await until('the filter', async () => (await page.locator('.strip .row').count()) === 1);
      await page.keyboard.press('Enter');
      await until('what was typed', async () => (await d.read()).key === 'c:us:noir');
      await d.picture('Noir');
      ok('the list is closed', (await page.locator('.strip').count()) === 0);
      await d.close();
    },

    /** Films: resume, seeking by key, pointer and held key, subtitles, speed, shape, the next episode, the place after a reload. */
    async film() {
      const d = await kit('desktop', 'pl-film');
      const { page, press } = d;
      await d.go('/', 'line:free,tune:300');
      const film = await d.film();
      await d.at(`/watch/${film}`);
      const first = await d.picture('the film where it was left');
      ok('it resumes', first.now > 600, first);
      await press('l');
      await until('30 s ahead', async () => Math.abs((await d.read()).now - first.now - 30) < 6);
      await press('ArrowLeft');
      await wait(300);
      const from = (await d.read()).now;
      await page.keyboard.down('ArrowRight');
      for (let i = 0; i < 22; i++) {
        await page.keyboard.down('ArrowRight');
        await wait(130);
      }
      await page.keyboard.up('ArrowRight');
      await wait(700);
      const run = (await d.read()).now - from;
      ok('a held key goes faster than a second at a time', run > 150, run);

      // The bar: a press, then a pull away from it for a slow drag.
      const bar = await page.locator('.scrub').boundingBox();
      const y = bar.y + bar.height / 2;
      await page.mouse.move(bar.x + bar.width * 0.5, y);
      await page.mouse.down();
      await page.mouse.move(bar.x + bar.width * 0.5, y - 150, { steps: 4 });
      ok('far from the bar it says so', (await page.locator('.peek').innerText()).includes('Slow'));
      await page.mouse.move(bar.x + bar.width * 0.6, y - 150, { steps: 4 });
      await page.mouse.up();
      await wait(500);
      const there = await d.read();
      ok('and moves a fifth as far', Math.abs(there.now / there.max - 0.52) < 0.012, there.now / there.max);

      await press('c');
      await page.getByRole('radio', { name: 'French' }).click();
      await page.keyboard.press('Escape');
      await until('subtitles', () => page.locator('.subs p').count(), 12_000);
      await page.mouse.move(500, 300);
      await page.mouse.move(520, 310);
      ok(
        'in the language that was chosen',
        /maison|lumi|allum|quelqu|personne/.test(await page.locator('.subs').innerText()),
      );
      await page.getByRole('button', { name: 'More', exact: true }).click();
      await page.getByRole('menuitem', { name: /Speed/ }).click();
      await page.getByRole('menuitemradio', { name: '1.5 times' }).click();
      ok('speed', (await d.read()).rate === 1.5);
      await page.getByRole('button', { name: 'More', exact: true }).click();
      await page.getByRole('menuitem', { name: /Picture shape/ }).click();
      await page.getByRole('menuitemradio', { name: /Fill the screen/ }).click();
      ok('shape', (await d.read()).fit === 'cover');
      await wait(400);
      await press('k');
      const left = await d.read();
      ok('paused before the reload', left.paused);
      await page.reload();
      await until('the same picture', async () => {
        const v = await d.read().catch(() => undefined);
        return v && v.paused && Math.abs(v.now - left.now) < 4 && v.shown > 0;
      });
      const back = await d.read();
      ok('shape, speed and place survive', back.fit === 'cover' && back.rate === 1.5, back);
      await until(
        'and the subtitles',
        async () => (await page.locator('[aria-label="Subtitles and audio"][aria-pressed=true]').count()) > 0,
      );

      // The next episode: offered in the credits, refused, offered again after another visit, and then it starts by itself.
      const show = await d.episode();
      await d.at(`/watch/${show}`);
      await d.picture('an episode');
      const credits = () =>
        page.evaluate(
          () => void (document.querySelector('video').currentTime = document.querySelector('video').duration - 50),
        );
      await credits();
      await until('the card', () => page.locator('.next').count());
      await page.keyboard.press('Escape');
      await wait(300);
      ok('Escape refuses it and stays', (await page.locator('.next').count()) === 0 && (await d.read()).key === show);
      await page.reload();
      await d.picture('the episode again');
      await credits();
      await until('the card again', () => page.locator('.next').count());
      await until('ten seconds later the next one', async () => (await d.read()).key !== show, 14_000);
      await d.picture('the next episode');
      await until('an intro to skip', () => page.getByRole('button', { name: 'Skip recap' }).count());
      await press('s');
      await wait(400);
      ok('S skips it', (await d.read()).now > 36, await d.read());
      await d.close();
    },

    /** Everything that keeps a picture from coming or going on, with the sentence and what can be pressed. */
    async trouble() {
      const d = await kit('desktop', 'pl-trouble');
      const { page } = d;
      const says = (what, ms) => until(`"${what}"`, () => page.getByText(what).filter({ visible: true }).count(), ms);
      const button = (name) => page.getByRole('button', { name });

      // Somebody else has the line: asked, refused, asked again, taken.
      await d.at(`/watch/${CHANNEL}`, 'line:kitchen,tune:300,asked:no');
      await says('Mila is watching');
      await button('Ask to switch').click();
      await says('Asking Mila');
      await says('Mila is still watching.', 9000);
      await button(/^Switch now/).click();
      await d.picture('after switching');

      // The TV takes it: the last picture stays with the sentence, and it can be taken back.
      await d.tell('do=stopped&kind=tv');
      await says('Living room TV switched to Fieldhouse. Your place is saved.');
      ok('the last picture is kept', (await page.locator('canvas.show').count()) === 1);
      await button('Take it back').click();
      await says('Only one thing can come in at a time.');
      await button(/^Switch to Terra/).click();
      await d.picture('taken back');

      // A question from another screen, over the picture.
      await d.tell('do=prompt');
      await says('Mila wants to watch Crest');
      await button('Keep watching').click();
      await wait(200);
      ok('it goes on', !(await d.read()).paused && (await page.locator('.prompt').count()) === 0);
      await d.tell('do=prompt&kind=still');
      await says('Still there?');
      await button('Keep it').click();

      // A copy this screen cannot decode: converted, without a word from anybody.
      await d.at(`/watch/${PLAIN}`, 'line:free,media:broken');
      await d.picture('the converted picture', 15_000);
      await page.keyboard.press('i');
      await says('converted (GPU)');
      await page.keyboard.press('i');
      // And one that never plays.
      await d.at(`/watch/${CHANNEL}`, 'line:free,media:unplayable');
      await says("This copy won't play on this screen. Another copy may.", 20_000);
      // A provider that does not answer; then it does.
      await d.at(`/watch/${CHANNEL}`, 'line:free,media:fail');
      await says("The provider isn't answering.", 9000);
      await d.tell('set=media:ok');
      await button('Try again').click();
      await d.picture('after trying again');

      // The house goes away and comes back: what was fetched plays on, then it says so, then it goes on by itself.
      await wait(1500);
      await d.tell('set=media:cut');
      await page.evaluate(() => void (document.querySelector('video').currentTime -= 400));
      await says("Can't reach the house", 12_000);
      await d.tell('set=media:ok');
      await until(
        'it goes on by itself',
        async () => {
          const a = (await d.read()).at;
          await wait(700);
          return (await d.read()).at > a + 0.4;
        },
        25_000,
      );

      // A film whose rest is waiting for the line.
      const film = await d.film();
      await d.at(`/watch/${film}`, 'line:free,film:line');
      const v = await d.picture('the part that is here');
      await page.evaluate((t) => void (document.querySelector('video').currentTime = t), v.at + 60);
      await says('The rest is waiting for its turn on the line.', 15_000);
      await d.tell('set=film:ok');
      await until(
        'the rest',
        async () => !(await page.getByText('waiting for its turn').count()) && !(await d.read()).paused,
        20_000,
      );
      await d.close();
    },

    /** Controls that go away, sound, windows, recording, moving to another screen, the small picture. */
    async around() {
      const d = await kit('desktop', 'pl-around');
      const { page, press } = d;
      await d.at(`/watch/${CHANNEL}`, 'line:free,tune:300,media:ok,film:ok');
      await d.picture();
      await page.mouse.move(600, 300);
      await page.mouse.move(640, 320);
      await until('controls on movement', d.controls);
      await until('gone three seconds later', async () => !(await d.controls()), 5000);
      await page.mouse.move(700, 330);
      const bar = await page.locator('.scrub').boundingBox();
      await page.mouse.move(bar.x + 300, bar.y + 10);
      await wait(4000);
      ok('they stay under a resting pointer', await d.controls());
      await page.mouse.move(700, 330);
      await page.mouse.click(700, 330);
      await until('a click pauses', async () => (await d.read()).paused);
      await wait(600); // two clicks in a row are something else
      await page.mouse.click(700, 330);
      await until('and plays', async () => !(await d.read()).paused);
      const loud = (await d.read()).volume;
      await page.mouse.wheel(0, 240);
      await wait(200);
      ok('the wheel is the volume', (await d.read()).volume < loud);
      await press('m');
      ok('M mutes', (await d.read()).muted);
      await press('m', 'b');
      await until('B takes the star off', () => page.getByText('no longer a favorite').count());
      await press('f');
      await until('full screen', () => page.evaluate(() => !!document.fullscreenElement));
      await press('f');
      await until('and back', () => page.evaluate(() => !document.fullscreenElement));

      await press('r');
      await page
        .getByRole('menuitem', { name: /^Record / })
        .first()
        .click();
      await until('it says so', () => page.getByText(/^Recording .* until/).count());
      await until('the button is lit', () => page.locator('[aria-label^="Recording "]').count());
      await press('r');
      await page.getByRole('menuitem', { name: /Keep a part/ }).click();
      await page.getByRole('slider', { name: 'Starts' }).focus();
      const start = await page.getByRole('slider', { name: 'Starts' }).getAttribute('aria-valuenow');
      await press('ArrowRight', 'ArrowRight', 'ArrowRight');
      ok(
        'the edge moves by seconds',
        Math.abs(
          Number(await page.getByRole('slider', { name: 'Starts' }).getAttribute('aria-valuenow')) - Number(start) - 3,
        ) <= 1,
      );
      const sent = page.waitForRequest((r) => r.url().endsWith('/api/recordings') && r.method() === 'POST');
      await page.getByRole('button', { name: 'Keep it' }).click();
      const kept = (await sent).postDataJSON();
      ok('it is kept from the reel', kept.fromReel === true && kept.stop > kept.start + 60, kept);
      await until('back at live', async () => /live/.test((await d.read()).text ?? '') && !(await d.read()).paused);

      // Night sound: the picture goes on with it.
      await page.keyboard.press('c');
      await page.getByRole('switch', { name: /Night sound/ }).click();
      await wait(600);
      ok(
        'night sound is on',
        (await page.getByRole('switch', { name: /Night sound/ }).getAttribute('aria-checked')) === 'true',
      );
      await page.keyboard.press('Escape');
      ok('and the picture moves', !(await d.read()).paused);

      // The small picture: it goes on, moves to a corner, grows, and gives everything back when it is closed.
      await wait(500);
      await page.keyboard.press('Escape');
      await until('the small picture', () => page.locator('.host.slot').count());
      await wait(500);
      const set = await page.locator('.corner').boundingBox();
      await page.mouse.move(set.x + 150, set.y + 100);
      await page.mouse.down();
      await page.mouse.move(300, 200, { steps: 8 });
      await page.mouse.up();
      await until('thrown to the top left', async () => (await page.locator('.corner').boundingBox()).x < 60);
      await wait(400);
      const box = await page.locator('.host').boundingBox();
      ok('the picture came along', box.x < 60 && box.y < 200, box);
      const grip = await page.locator('.grip').boundingBox();
      await page.mouse.move(grip.x + 8, grip.y + 8);
      await page.mouse.down();
      await page.mouse.move(grip.x + 168, grip.y + 98, { steps: 6 });
      await page.mouse.up();
      await wait(300);
      ok('and is larger', (await page.locator('.host').boundingBox()).width > box.width + 100);
      await page.locator('.corner .set').hover();
      await page.getByRole('button', { name: 'Full picture', exact: true }).click();
      await until('full again', () => page.locator('.host.full').count());

      // Another screen: sent there, and the notice brings it back.
      await page.mouse.move(600, 300);
      await page.mouse.move(620, 310);
      await page.getByRole('button', { name: 'More', exact: true }).click();
      await page.getByRole('menuitem', { name: /Other screens/ }).click();
      await page.getByRole('button', { name: 'Play there' }).click();
      await until('it goes on there', () => page.getByText(/goes on at Kitchen iPad/).count());
      await until('and not here', () => page.evaluate(() => document.querySelector('video').paused));
      await page.getByRole('button', { name: 'Bring it back' }).click();
      await d.picture('back here');
      // Moved to the corner by the page that closed: the reload brings the small one back too.
      await page.reload();
      await d.picture('the small picture after a reload', 15_000);
      await d.close();
    },

    /** Fingers on a phone: taps, double taps, a pull down to the small picture, and throwing that away. */
    async touch() {
      const d = await kit('phone', 'pl-touch');
      const { page } = d;
      const cdp = await page.context().newCDPSession(page);
      const finger = async (from, to, steps = 8, ms = 14) => {
        const t = (type, p) =>
          cdp.send('Input.dispatchTouchEvent', { type, touchPoints: p ? [{ x: p[0], y: p[1] }] : [] });
        await t('touchStart', from);
        for (let i = 1; i <= steps; i++) {
          await t('touchMove', [from[0] + ((to[0] - from[0]) * i) / steps, from[1] + ((to[1] - from[1]) * i) / steps]);
          await wait(ms);
        }
        await t('touchEnd');
      };
      await d.go('/', 'line:free,tune:300');
      const film = await d.film();
      await d.at(`/watch/${film}`);
      const v = await d.picture();
      const box = await page.locator('.host').boundingBox();
      ok('upright, the picture is above the controls', box.y > 40 && box.height < 240, box);
      ok('and they do not cover it', (await page.locator('.page > .under').boundingBox()).y >= box.y + box.height - 1);
      const y = box.y + 100;
      await page.touchscreen.tap(350, y);
      await page.touchscreen.tap(350, y);
      await page.touchscreen.tap(350, y);
      await until('three taps are a minute ahead', async () => Math.abs((await d.read()).now - v.now - 60) < 8);
      const hit = await page.evaluate(() => {
        const out = [];
        for (const b of document.querySelectorAll('.under button, .top button')) {
          const r = b.getBoundingClientRect();
          if (r.width && (r.width < 40 || r.height < 40))
            out.push([b.getAttribute('aria-label') ?? b.textContent, r.width, r.height]);
        }
        return out;
      });
      ok('everything is large enough for a finger', hit.length === 0, hit);
      await finger([200, y], [205, y + 260]);
      await until('pulled down to the small picture', () => page.locator('.dock').count());
      await wait(500);
      ok('it goes on', !(await d.read()).paused);
      const dock = await page.locator('.dock').boundingBox();
      await finger([200, dock.y + 30], [200, dock.y - 60]);
      await until('pulled up again', () => page.locator('.host.full').count());
      await finger([200, y], [205, y + 260]);
      await until('small again', () => page.locator('.dock').count());
      await wait(500);
      await finger([120, dock.y + 30], [360, dock.y + 34]);
      await until('thrown away', async () => (await page.locator('.dock').count()) === 0);

      // On its side: the picture has the whole screen, a tap brings the controls and another takes them away.
      await page.setViewportSize({ width: 844, height: 390 });
      await d.at(`/watch/${CHANNEL}`);
      await d.picture();
      await until('controls gone', async () => !(await d.controls()), 5000);
      await page.touchscreen.tap(420, 180);
      await until('a tap brings them', d.controls);
      await wait(400); // two in a row would be a pause
      await page.touchscreen.tap(420, 180);
      await until('and another takes them', async () => !(await d.controls()));
      await d.close();
    },

    /** A remote: the picture first, OK for the controls, Left for the channels, Back one step at a time. */
    async remote() {
      const d = await kit('tv', 'pl-tv');
      const { page, press } = d;
      const label = () => page.evaluate(() => document.activeElement?.getAttribute('aria-label') ?? '');
      await d.at(`/watch/${CHANNEL}`, 'line:free,tune:300');
      await d.picture();
      await until('alone', async () => !(await d.controls()), 9000);
      await press('Enter');
      ok('OK opens the controls on Pause', (await d.controls()) && (await label()) === 'Pause', await label());
      await press('ArrowRight');
      ok('Right moves along them', (await label()).startsWith('Back 10'), await label());
      await press('ArrowUp');
      ok('Up is the bar', (await label()) === 'Place on the reel', await label());
      await press('ArrowLeft', 'ArrowLeft', 'ArrowLeft', 'ArrowLeft');
      await until('Left on the bar goes back', async () => {
        const v = await d.read();
        return v.max - v.now > 20;
      });
      await press('Escape');
      ok('Back takes the controls away first', !(await d.controls()) && (await d.read()).key === CHANNEL);
      await press('End');
      await wait(900);
      await press('ArrowLeft');
      await until('Left opens the channels', () => page.locator('.strip [data-item]:focus').count());
      await press('ArrowDown', 'Enter');
      await until('OK tunes', async () => (await d.read()).key !== CHANNEL);
      await d.picture('the next channel');
      await d.tell('do=stopped&kind=tv');
      await until('the first button has the focus', async () =>
        page.evaluate(() => !!document.activeElement?.closest('button')?.textContent?.includes('Watch Fieldhouse too')),
      );
      await press('ArrowRight');
      const second = await page.evaluate(() => document.activeElement?.outerHTML.slice(0, 300));
      ok('and Right the second', second?.includes('Take it back'), second);
      await press('Escape');
      await until('Back leaves', () => page.evaluate(() => !location.pathname.startsWith('/watch')));
      await d.close();
    },

    /** Browsers that make no sound without a press: it starts anyway, says so, and any press turns it on. */
    async quiet() {
      const d = await kit('desktop', 'pl-quiet', { quiet: true });
      const { page } = d;
      await d.at(`/watch/${CHANNEL}`, 'line:free,tune:300');
      await wait(2500); // asking the page anything counts as a press, so nothing is asked before it has started
      const v = await d.picture('a picture without a press');
      ok('without sound', v.muted);
      ok('and a button that says so', await page.getByRole('button', { name: 'Turn the sound on' }).count());
      await page.mouse.click(600, 300);
      await until('any press turns it on', async () => !(await d.read()).muted);
      ok('and does nothing else', !(await d.read()).paused);
      await d.close();
    },
  };
};
