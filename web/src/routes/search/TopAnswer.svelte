<script lang="ts">
  import { cardHref, cardPress } from '../../lib/actions';
  import { marks, session, type Card } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { firstDo, secondDo, type Do } from '../../lib/does';
  import { onNow } from '../../lib/format/onair';
  import { around, clockTime, left, midway, through } from '../../lib/format/time';
  import { over } from './over';
  import { answerMenu, canSave, isSaved, saveLabel, toggleSaved } from './saved.svelte';
  import { calledOf, subOf, teamCode } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import {
    Button,
    contextMenu,
    Icon,
    IconButton,
    KeyHint,
    menu,
    Plate,
    Poster,
    Progress,
    viewEvent,
    Wide,
  } from '../../lib/ui';

  interface Props {
    card: Card;
    /** Opens the page about it. */
    onopen: (c: Card) => void;
    ondone: () => void;
  }
  let { card, onopen, ondone }: Props = $props();

  const KIND: Record<string, string> = {
    channel: 'Channel',
    event: 'Event',
    film: 'Movie',
    show: 'Show',
    episode: 'Episode',
    recording: 'Recording',
    program: 'On TV',
    person: 'Person',
  };
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const phone = $derived(look.frame === 'phone');
  const on = $derived(onNow(card.on, now));
  const event = $derived(card.kind === 'event' ? viewEvent(card) : undefined);
  const first = $derived(firstDo(card, now));
  const second = $derived(secondDo(card, now));
  const kept = $derived(card.kind === 'channel' ? marks.fav(card) : marks.listed(card));
  const facts = $derived.by((): string[] => {
    if (card.kind === 'channel') return [card.number ? `Channel ${card.number}` : 'Channel'];
    if (card.kind === 'program' || event) {
      const begins = event?.begins ?? card.starts ?? 0;
      return [
        card.sub ?? KIND[card.kind]!,
        begins
          ? on && begins <= now
            ? `Started ${clockTime(begins, h24)}`
            : (over(card, now, h24) ?? around(begins, now, h24))
          : '',
      ];
    }
    return [
      KIND[card.kind] ?? '',
      card.year ? String(card.year) : '',
      card.speech ?? '',
      card.kind === 'show' ? '' : (subOf(card, now, h24) ?? ''),
    ];
  });
  const art = $derived(
    card.kind === 'channel' || card.kind === 'program' || event
      ? 'plate'
      : card.kind === 'episode' || card.kind === 'recording'
        ? 'wide'
        : 'poster',
  );
  const items = () => answerMenu(card);
  /** Over its menu no hours stand beside the name. */
  const name = () => calledOf(card, h24);
  function act(it: Do) {
    if (it.opens) return onopen(card);
    it.run();
    if (it.plays) ondone();
  }
</script>

<section class="top" data-hue={card.hue} aria-label="Top result" {@attach contextMenu(items, name)}>
  <a class="art {art}" href={cardHref(card)} onclick={(e) => cardPress(card, e)} tabindex="-1" aria-hidden="true">
    {#if event?.sides}
      <Plate name={teamCode(event.sides[0])} hue={card.hue} width={phone ? 3.5 : 4.5} />
      <Plate name={teamCode(event.sides[1])} hue={card.hue} width={phone ? 3.5 : 4.5} />
    {:else if art === 'plate'}
      <Plate
        name={card.kind === 'program' ? (card.sub ?? card.title) : card.title}
        logo={card.logo}
        plate={card.plate}
        hue={card.hue}
        width={phone ? 5.5 : 8}
      />
    {:else if art === 'wide'}<Wide {card} width={176} />
    {:else}<Poster {card} width={96} />{/if}
  </a>
  <div class="words">
    <h2 class="t-title cut-2">{card.title}</h2>
    <p class="facts t-label num">
      {#each facts.filter(Boolean) as f, i (i)}<span class="cut">{f}</span>{/each}
      {#if card.rating}<span class="rate"><Icon name="starOn" size={0.8125} />{card.rating.toFixed(1)}</span>{/if}
      {#if card.badges?.includes('4K')}<span>4K</span>{/if}
      {#if card.inHouse}<span class="rate"><Icon name="inHouse" size={1} />Saved on server</span>{/if}
    </p>
    {#if card.kind === 'channel'}
      <p class="t-label cut">{on?.title ?? 'No program information'}</p>
      {#if on?.stop}
        <div class="rail t-small num">
          <Progress value={through(on.start, on.stop, now)} hue label={left(on.stop - now)} />
          <span>{left(on.stop - now)}</span>
        </div>
      {/if}
    {:else if on?.stop && on.next}<p class="t-small ink-2 cut">{midway(`Then ${on.next}`)}</p>{/if}
  </div>
  <div class="do" data-nav="row">
    <Button kind="primary" icon={first.icon} data-autofocus data-fk="{card.key}!" onclick={() => act(first)}>
      {first.label}{#if look.frame === 'desktop'}<span class="key"><KeyHint keys="Enter" /></span>{/if}
    </Button>
    {#if second}
      <Button icon={second.icon} onclick={() => act(second)}>
        {second.label}
      </Button>
    {/if}
    {#if card.kind === 'channel'}
      <IconButton
        icon={kept ? 'starOn' : 'star'}
        label={kept ? 'Remove from favorites' : 'Add to favorites'}
        pressed={kept}
        onclick={() => marks.setFavorite(card.key, !kept, card.title)}
      />
    {:else if card.kind === 'film' || card.kind === 'show'}
      <IconButton
        icon={kept ? 'check' : 'plus'}
        label={kept ? 'Remove from watchlist' : 'Add to watchlist'}
        pressed={kept}
        onclick={() => marks.setListed(card.key, !kept, card.title)}
      />
    {:else if canSave(card)}
      <IconButton
        icon={isSaved(card) ? 'check' : 'plus'}
        label={saveLabel(card)}
        pressed={isSaved(card)}
        onclick={() => toggleSaved(card)}
      />
    {/if}
    <IconButton
      icon="more"
      label="More for {card.title}"
      onclick={(e) => menu.open(items(), { at: e.currentTarget, title: name() })}
    />
  </div>
</section>

<style>
  .top {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s24);
    min-height: 11rem;
    padding: var(--s16) var(--s24) var(--s16) var(--s16);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--wash);
  }
  .art {
    display: grid;
    gap: var(--s4);
    -webkit-touch-callout: none;
  }
  .art.plate {
    padding-left: var(--s8);
  }
  .top :global(.plate.none) {
    background: var(--glass-0);
  }
  .art.poster {
    width: 6rem;
  }
  .art.wide {
    width: 11rem;
  }
  .words {
    display: grid;
    gap: 0.375rem;
    min-width: 0;
  }
  .facts {
    display: flex;
    gap: 0.875rem;
    min-width: 0;
    color: var(--ink-2);
    white-space: nowrap;
  }
  .rate {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }
  .rail {
    display: flex;
    align-items: center;
    gap: 0.625rem;
    max-width: 22rem;
    color: var(--ink-2);
  }
  .rail > :global(.progress) {
    flex: 1;
  }
  .do {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
  .do > :global(.plain) {
    background: var(--glass-0);
  }
  .key {
    display: inline-block;
    margin-left: 0.625rem;
  }
  .key :global(kbd) {
    color: inherit;
    opacity: 0.72;
  }
  /* Under the words where the two do not fit side by side: counted in the text's size, as large text takes that room. */
  @media (max-width: 77.5rem) {
    .top {
      grid-template-columns: auto minmax(0, 1fr);
      gap: var(--s12) var(--s16);
    }
    .do {
      grid-column: 1 / -1;
    }
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .top {
      min-height: 10.5rem;
      margin: 0 var(--s8);
      padding: var(--s16);
    }
    :global(:root:not([data-tv])) .art.plate {
      padding-left: 0;
    }
    :global(:root:not([data-tv])) .art.poster {
      width: 4.25rem;
    }
    :global(:root:not([data-tv])) .art.wide {
      width: 7rem;
    }
    :global(:root:not([data-tv])) .do > :global(.primary) {
      flex: 1;
    }
  }
  @media (max-width: 560px) {
    .do > :global(.plain.button) {
      display: none;
    }
  }
  /* Large text in a narrow window: the facts and buttons take lines of their own, and the picture leaves the words its width. */
  @media (max-width: 40rem) {
    .facts,
    .do {
      flex-wrap: wrap;
    }
  }
  @media (max-width: 19rem) {
    .rail {
      flex-wrap: wrap;
    }
    .rail > :global(.progress) {
      flex: 1 0 6rem;
    }
  }
  @media (max-width: 17rem) {
    :global(:root:not([data-tv])) .top {
      grid-template-columns: minmax(0, 1fr);
      margin: 0;
      padding: var(--s12);
    }
    .art {
      display: none;
    }
    h2 {
      -webkit-line-clamp: 4;
      line-clamp: 4;
    }
    .facts > span {
      white-space: normal;
    }
  }
  /* The letters take their part of the width. */
  :global([data-tv]) .top {
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--s12) var(--s24);
  }
  :global([data-tv]) .do {
    grid-column: 1 / -1;
  }
</style>
