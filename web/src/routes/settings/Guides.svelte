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
      wrong = 'The whole address, beginning with http:// or https://.';
      return;
    }
    const change = { address: address.trim(), ...(name.trim() ? { name: name.trim() } : {}) };
    if (await ask('own', () => later.addGuide(change), 'Added. Its listings come in now.')) address = name = '';
  }

  function standing(s: GuideSource): string {
    if (!s.on) return 'Off';
    if (s.busy) return s.fetched ? 'Finding your channels in it' : 'Coming in for the first time';
    if (s.problem && !s.channels) return 'Nothing from it yet';
    const found = s.channels ? `${many(s.channels, 'channel')} of yours` : 'None of your channels are in it';
    return [found, s.channels && s.until ? `until ${within(dayName(s.until, now))}` : ''].filter(Boolean).join(', ');
  }
  const remove = (s: GuideSource) =>
    void ask(s.id, () => later.removeGuide(s.id), `${s.name} is gone. The provider's own listings are back.`);
</script>

{#if g}
  <section>
    <p class="t-body ink-2">
      {#if g.own && g.own > now}
        Your provider's own guide ends at {within(when(g.own, now, h24))} for most channels.
      {:else}
        Your provider's own guide has nothing for the hours to come.
      {/if}
      An extra guide reaches days ahead, and knows episodes, new and live, and ratings for kids.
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
                  {s.host}{#if s.fetched}, asked {within(ago(s.fetched, now))}{/if}
                </p>
                <IconButton
                  icon="more"
                  label={`More for ${s.name}`}
                  size="s"
                  onclick={(e: MouseEvent) =>
                    menu.open(
                      [
                        {
                          label: 'Look for a newer one now',
                          icon: 'refresh',
                          run: () => void ask(s.id, () => later.checkGuide(s.id), `${s.name} is being asked.`),
                        },
                        null,
                        { label: 'Remove', icon: 'trash', run: () => remove(s) },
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
          title="Only the provider's guide"
          say="Add one below and tomorrow night fills in."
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
              onclick={() => void ask(o.id, () => later.addGuide({ offer: o.id }), `${o.name} is coming in.`)}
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
      title="Free guides"
      note={`Files a volunteer collects and gives away at ${g.offers[0]?.host ?? 'a public address'}. Nobody here runs it: it may be wrong, or gone tomorrow. Adding one lets this server fetch it once a day.`}
    >
      {#if ours.length}{@render offers(ours)}{:else}<p class="t-body ink-2">
          You have the ones for your countries.
        </p>{/if}
      {#if more}{@render offers(others)}
      {:else if others.length}
        <div><Button kind="quiet" icon="globe" onclick={() => (more = true)}>Other countries</Button></div>
      {/if}
    </Item>
  </section>

  <section>
    <Item id="guides-own" title="A guide of your own" note="The address of an XMLTV file, packed (.gz) or not.">
      <form class="own" onsubmit={(e) => void addOwn(e)}>
        <Field bind:value={address} label="Address" type="url" inputmode="url" autocomplete="off" error={wrong} />
        <Field bind:value={name} label="Name" hint="If you like" autocomplete="off" maxlength={60} />
        <div><Button type="submit" busy={busy === 'own'}>Add this guide</Button></div>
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
