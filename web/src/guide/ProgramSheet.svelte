<script lang="ts">
  import { cardHref } from '../lib/actions';
  import { data, session, type Card } from '../lib/api';
  import type { Program } from '../lib/api/model';
  import { clock } from '../lib/clock.svelte';
  import { around, dateOf, left, through } from '../lib/format/time';
  import { actsOf, flagOf, phaseOf, programs, whenOf, type On } from '../lib/guide/programs.svelte';
  import { recordingWords } from '../lib/record';
  import RecordMark from '../lib/RecordMark.svelte';
  import { Art, Button, Plate, Progress, RowCard, Sheet, Skeleton } from '../lib/ui';
  import { router } from '../router';

  interface Props {
    open: boolean;
    /** What it is about. It stays while the sheet closes. */
    of: { on: On; p: Program } | undefined;
  }
  let { open = $bindable(), of }: Props = $props();

  const now = $derived(clock.minute);
  const answer = $derived(of && open ? data.program(of.on.key, of.p.s) : undefined);
  const about = $derived(answer?.data);
  const acts = $derived(of ? actsOf(of.on, of.p, now, about?.actions, about) : []);
  /** "Rated TV-14, first shown Dec 4, 2019". */
  const facts = $derived(
    about
      ? [
          about.rating && `Rated ${about.rating}`,
          about.aired ? `first shown ${dateOf(about.aired)}` : about.year && `released ${about.year}`,
        ]
          .filter(Boolean)
          .join(', ')
          .replace(/^./, (x) => x.toUpperCase())
      : '',
  );
  const phase = $derived(of ? phaseOf(of.p, now) : 'on');
  const planned = $derived(of && programs().recordState(of.on.key, of.p));
  const parts = $derived(of ? programs().partsSaid(of.on.key, of.p) : []);
  const told = $derived(acts.some((a) => a.on && a.id === 'remind'));
  /** These answer on the button itself; the others lead away. */
  const stays = (id: string) => /^(?:record|remind|save)/.test(id);
  const channelCard = $derived<Card | undefined>(
    of && about ? { ...about.channel, on: undefined, sub: undefined } : undefined,
  );
</script>

<Sheet bind:open title={of?.p.t ?? 'Program'} size="m">
  {#if of}
    <div class="all" data-hue={of.p.h ?? of.on.hue}>
      <div class="head">
        <Plate name={of.on.name} logo={of.on.logo} plate={of.on.plate} hue={of.on.hue} width={4} />
        <div class="facts">
          {#if of.p.sub || of.p.n}<p class="t-label">{[of.p.n, of.p.sub].filter(Boolean).join(', ')}</p>{/if}
          <p class="t-label ink-2">{of.on.name}</p>
          <p class="t-label ink-2 num">
            {[whenOf(of.p, now, session.prefs.clock24), flagOf(of.p)].filter(Boolean).join(', ')}
          </p>
          {#if facts}<p class="t-small ink-2 num">{facts}</p>{/if}
          <!-- The buttons say what a press does; what is already set is said here. -->
          {#if told || (planned && !parts.length)}<p class="t-label" role="status">
              {told
                ? `Reminder set${planned && !parts.length ? ', ' : ''}`
                : ''}{#if planned && !parts.length}<RecordMark state={planned} said />
                {recordingWords(planned)}{/if}
            </p>{/if}
          <!-- Only a stretch of it is booked: which one, and by what. -->
          {#if planned && parts.length}<p class="t-label" role="status">
              <RecordMark state={planned} said />
              {parts.join(' ')}
            </p>{/if}
        </div>
        {#if about?.art}<div class="art"><Art id={about.art} width={160} fit="cover" /></div>{/if}
      </div>
      {#if phase === 'on'}
        <div class="bar">
          <Progress value={through(of.p.s, of.p.e, now)} hue label={left(of.p.e - now)} />
          <span class="t-small ink-2 num">{left(of.p.e - now)}</span>
        </div>
      {/if}
      <p class="t-body desc">
        {#if about?.desc}{about.desc}
        {:else if answer?.error && !about}
          Couldn't load the description. {answer.error.message}
          <Button size="s" kind="quiet" busy={answer.busy} onclick={() => void answer.refresh()}>Try again</Button>
        {:else if about}No further description.
        {:else}<Skeleton w="80%" />{/if}
      </p>
      <div class="do" data-nav="grid">
        {#each acts as a, i (a.id)}
          <Button
            kind={i === 0 && !a.on ? 'primary' : 'plain'}
            icon={a.icon}
            pressed={a.on}
            note={a.note}
            data-autofocus={i === 0 ? '' : undefined}
            onclick={() => {
              if (!stays(a.id)) open = false;
              a.run();
            }}
          >
            {a.label}
          </Button>
        {:else}
          <p class="t-label ink-2">This program has ended, and this channel has no catch-up.</p>
        {/each}
      </div>

      {#if about?.title}
        <section>
          <h3 class="t-label ink-2">In your library</h3>
          <div class="list" data-nav="list"><RowCard card={about.title} href={cardHref(about.title)} /></div>
        </section>
      {/if}
      {#if about?.also?.length}
        <section>
          <h3 class="t-label ink-2">Also on</h3>
          <div class="list" data-nav="list">
            {#each about.also as c (`${c.key}/${c.starts}`)}<RowCard
                card={{ ...c, title: c.sub ?? c.title, sub: undefined }}
                sub={around(c.starts ?? 0, now, session.prefs.clock24)}
              />{/each}
          </div>
        </section>
      {/if}
      {#if channelCard}
        <Button
          kind="quiet"
          icon="calendar"
          onclick={() => router.go(router.href('channel', { key: of.on.key }, { at: of.p.s }))}
        >
          Schedule for {of.on.name}
        </Button>
      {/if}
    </div>
  {/if}
</Sheet>

<style>
  .all {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: start;
    gap: var(--s16);
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--s16);
  }
  .facts {
    display: grid;
    gap: 0.125rem;
    min-width: 0;
  }
  .art {
    position: relative;
    flex: none;
    width: 7.5rem;
    margin-inline-start: auto;
    aspect-ratio: 16/9;
    overflow: hidden;
    border-radius: var(--tube-s);
  }
  .bar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s12);
    width: 100%;
  }
  .desc {
    max-width: 34rem;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  section {
    width: 100%;
  }
  .list {
    margin: var(--s4) calc(-1 * var(--s8)) 0;
  }
</style>
