<script lang="ts">
  import { ApiError, events, notices, session, type Guides, type GuideSource } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { ago, dayName, when, within } from '../../lib/format/time';
  import { many } from '../../lib/format/words';
  import { Button, EmptyState, Field, IconButton, menu, Skeleton, Switch } from '../../lib/ui';
  import Item from './Item.svelte';
  import { later, laterData } from '../../lib/api/later';

  const answer = $derived(laterData.guides());
  const g = $derived(answer.data);
  const h24 = $derived(session.prefs.clock24);
  const now = $derived(clock.minute);
  $effect(() => events.on('changed', (c) => void (c.what === 'guides' && answer.refresh())));

  /** What is being asked for, so that its button can say so and no other. */
  let busy = $state<string>();
  async function ask(what: string, call: () => Promise<Guides>, said?: string): Promise<boolean> {
    if (busy) return false;
    busy = what;
    try {
      const next = await call();
      answer.patch(() => next);
      if (said) notices.say(said, { kind: 'good' });
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    } finally {
      busy = undefined;
    }
  }

  const ours = $derived(g?.offers.filter((o) => o.ours) ?? []);
  const others = $derived(g?.offers.filter((o) => !o.ours) ?? []);
  let more = $state(false);

  let address = $state('');
  let name = $state('');
  let wrong = $state('');
  async function addOwn(e: SubmitEvent) {
    e.preventDefault();
    wrong = '';
    if (!/^https?:\/\/\S+$/i.test(address.trim())) {
      wrong = 'Enter the whole address, starting with http:// or https://.';
      return;
    }
    const change = { address: address.trim(), ...(name.trim() ? { name: name.trim() } : {}) };
    if (await ask('own', () => later.addGuide(change), 'Guide added. Downloading its listings.')) address = name = '';
  }

  function standing(s: GuideSource): string {
    if (!s.on) return 'Off';
    if (s.busy) return s.fetched ? 'Matching your channels' : 'Downloading listings';
    if (s.problem && !s.channels) return 'No listings received';
    const found = s.channels ? `${many(s.channels, 'channel')} of yours` : 'No matching channels';
    return [found, s.channels && s.until ? `until ${within(dayName(s.until, now))}` : ''].filter(Boolean).join(', ');
  }
  const remove = (s: GuideSource) => void ask(s.id, () => later.removeGuide(s.id), `Removed ${s.name}.`);
</script>

{#if g}
  <section>
    <p class="t-body ink-2">
      {#if g.own && g.own > now}
        Most channels have listings through {within(when(g.own, now, h24))}.
      {:else}
        Your provider has no upcoming listings.
      {/if}
      Another guide can add listings for days ahead, episode details and age ratings.
    </p>
    <Item id="guides-list">
      {#if g.sources.length}
        <ul class="list" data-nav="list">
          {#each g.sources as s (s.id)}
            <li>
              <Switch
                checked={s.on}
                label={s.name}
                note={standing(s)}
                onchange={(on) => void ask(s.id, () => later.editGuide(s.id, { on }))}
              />
              <div class="more">
                <p class="t-small ink-3">
                  {s.host}{#if s.fetched}, checked {within(ago(s.fetched, now))}{/if}
                </p>
                <IconButton
                  icon="more"
                  label={`More for ${s.name}`}
                  size="s"
                  onclick={(e: MouseEvent) =>
                    menu.open(
                      [
                        {
                          label: 'Check for updates',
                          icon: 'refresh',
                          run: () => void ask(s.id, () => later.checkGuide(s.id), `Checking ${s.name} for updates.`),
                        },
                        null,
                        { label: 'Remove', note: 'Its listings go with it.', icon: 'trash', run: () => remove(s) },
                      ],
                      { at: e.currentTarget as HTMLElement, title: s.name },
                    )}
                />
              </div>
              {#if s.problem && s.on}<p class="t-small trouble" role="status">{s.problem}</p>{/if}
            </li>
          {/each}
        </ul>
      {:else}
        <EmptyState
          small
          icon="guide"
          title="Using your provider's guide"
          say="Add a guide below to see further ahead."
        />
      {/if}
    </Item>
  </section>

  {#snippet offers(list: typeof ours)}
    <ul class="list" data-nav="list">
      {#each list as o (o.id)}
        <li class="offer">
          <div>
            <p class="t-label">{o.name}</p>
            <p class="t-small ink-2 num">{o.note}, {o.mb} MB a day</p>
          </div>
          <div class="add">
            <Button
              size="s"
              busy={busy === o.id}
              aria-label={`Add ${o.name}`}
              onclick={() => void ask(o.id, () => later.addGuide({ offer: o.id }), `Downloading ${o.name}.`)}
            >
              Add
            </Button>
          </div>
        </li>
      {/each}
    </ul>
  {/snippet}

  <section>
    <Item
      id="guides-free"
      title="Community guides"
      note={`Unofficial listings that volunteers collect, from ${g.offers[0]?.host ?? 'a public source'}. Nobody here runs it: they may be wrong or stop. Your server checks once a day.`}
    >
      {#if ours.length}{@render offers(ours)}{:else}<p class="t-body ink-2">
          You already have the guides for your countries.
        </p>{/if}
      {#if more}{@render offers(others)}
      {:else if others.length}
        <div><Button kind="quiet" icon="globe" onclick={() => (more = true)}>Other countries</Button></div>
      {/if}
    </Item>
  </section>

  <section>
    <Item
      id="guides-own"
      title="Add a custom guide"
      note="Enter the address of an XMLTV file. Compressed .gz files work too."
    >
      <form class="own" onsubmit={(e) => void addOwn(e)}>
        <Field bind:value={address} label="Guide URL" type="url" inputmode="url" autocomplete="off" error={wrong} />
        <Field bind:value={name} label="Name" hint="Optional" autocomplete="off" maxlength={60} />
        <div><Button type="submit" busy={busy === 'own'}>Add guide</Button></div>
      </form>
    </Item>
  </section>
{:else if answer.error}
  <p class="t-body">{answer.error.message}</p>
  <Button onclick={() => void answer.refresh()}>Try again</Button>
{:else}
  <Skeleton w="60%" /><Skeleton w="80%" /><Skeleton w="40%" />
{/if}

<style>
  .list {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    padding-block: var(--s8);
  }
  li + li {
    border-top: 1px solid var(--line-1);
  }
  .more,
  .offer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12);
  }
  .more p {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .add {
    flex: none;
  }
  .trouble {
    color: var(--warn);
  }
  .own {
    display: grid;
    gap: var(--s12);
    max-width: 30rem;
  }
</style>
