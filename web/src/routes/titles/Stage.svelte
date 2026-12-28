<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { TitlePage } from '../../lib/api';
  import { langName } from '../../lib/format/langs';
  import { span } from '../../lib/format/time';
  import { many } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import { Art, Icon, Poster } from '../../lib/ui';
  import { router } from '../../router';

  /**
   * The top of a title's page: its picture and what it is. Three ways to draw it, from what the provider gave: wide art that
   * runs off the right edge; a poster standing on a field in its own color; and nothing at all, where the name is the art.
   */
  interface Props {
    page: TitlePage;
    children: Snippet;
  }
  let { page, children }: Props = $props();
  const card = $derived(page.card);
  const t = $derived(page.title);
  const phone = $derived(look.frame === 'phone');
  const how = $derived(card.wide ? 'wide' : card.poster ? 'poster' : 'none');

  const episodes = $derived(page.seasons?.filter((s) => s.number > 0));
  const length = $derived(
    card.kind === 'show'
      ? episodes?.length
        ? `${many(episodes.length, 'season')}, ${many(
            episodes.reduce((n, s) => n + s.episodes.length, 0),
            'episode',
          )}`
        : ''
      : t.runtimeMin
        ? span(t.runtimeMin * 60)
        : '',
  );
  const foreign = $derived(
    t.langs?.length && !t.langs.includes('en') ? t.langs.slice(0, 2).map(langName).join(', ') : '',
  );
  const wall = $derived(card.kind === 'show' ? 'showsAll' : 'moviesAll');
  const slug = (g: string) =>
    g
      .toLowerCase()
      .replace(/&/g, ' and ')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '');

  // A plot that arrives later finds its place kept.
  // svelte-ignore state_referenced_locally
  const late = page.pending ?? false;
  let whole = $state(false);
  let plot = $state<HTMLElement>();
  let cut = $state(false);
  $effect(() => {
    void t.plot;
    if (!plot) return;
    const el = plot;
    const read = () => {
      if (!whole) cut = el.scrollHeight > el.clientHeight + 2;
    };
    const watch = new ResizeObserver(read);
    watch.observe(el);
    return () => watch.disconnect();
  });
  const size = $derived(card.title.length > 70 ? 'title' : phone && card.title.length > 24 ? 'title' : 'display');
</script>

<header
  class={['stage', `by-${how}`, { phone, tv: look.tv }]}
  data-hue={card.hue ?? 'film'}
  style:--tone={card.poster && card.tone ? card.tone : null}
>
  <div class="art" aria-hidden="true">
    {#if card.wide}
      <Art id={card.wide} width={phone ? 640 : 1100} tone={undefined} eager />
    {:else}
      <span class="ring"></span>
    {/if}
  </div>
  {#if (phone && how !== 'none') || how === 'poster'}
    <div class="stand"><Poster {card} width={phone ? 128 : 256} eager /></div>
  {/if}

  <div class="name">
    {#if how === 'none'}<span class="tape" aria-hidden="true"></span>{/if}
    <h1 class="t-{size}">{card.title}</h1>
    <p class="facts t-label num">
      {#if card.year}<span>{card.year}</span>{/if}
      {#if length}<span>{length}</span>{:else if late}<span class="kept">&nbsp;</span>{/if}
      {#if card.rating}<span class="rate">
          <Icon name="starOn" size={0.8125} /><span class="vh">Rated</span>{card.rating.toFixed(1)}
        </span>{/if}
      {#each (t.genres ?? []).slice(0, 3) as g (g)}
        <a href={router.href(wall, {}, { genre: slug(g) })} tabindex={look.remote ? -1 : undefined}>{g}</a>
      {/each}
      <!-- The line under the buttons says it better when it is there. -->
      {#if foreign && !page.speech}<span>{foreign}</span>{/if}
    </p>
  </div>

  <div class="rest">
    <div class={['plot', { late }]}>
      {#if t.plot}
        <p bind:this={plot} class={['t-body', { whole }]}>{t.plot}</p>
        {#if (cut || whole) && !look.tv}
          <button type="button" class="t-label ink-2" onclick={() => (whole = !whole)}>
            {whole ? 'Less' : 'Read all of it'}
          </button>
        {/if}
      {:else if page.pending}
        <p class="t-body wait" aria-hidden="true"><span></span><span></span><span></span></p>
        <span class="vh" role="status">Getting the details</span>
      {/if}
    </div>
    {@render children()}
  </div>
</header>

<style>
  .stage {
    --text: 38rem;
    position: relative;
    isolation: isolate;
    display: grid;
    grid-template-columns: minmax(0, var(--text));
    align-content: end;
    gap: var(--s16);
    min-height: 26rem;
    margin: calc(-1 * var(--s16)) calc(-1 * var(--gutter)) var(--s32);
    padding: var(--s48) var(--gutter) var(--s24);
  }
  .art {
    position: absolute;
    inset: 0;
    z-index: -1;
    overflow: hidden;
    background: var(--wash);
  }

  .art::after {
    content: '';
    position: absolute;
    inset: 0;
    background: linear-gradient(to top, var(--glass-0), var(--glass-0-clear) 45%);
  }

  /* Wide art fills the right two thirds and gives way to the glass where the words are. */
  .by-wide .art {
    inset: 0 0 0 auto;
    width: 68%;
    max-height: 30rem;
    background: var(--glass-1);
  }
  .by-wide .art::after {
    background:
      linear-gradient(to top, var(--glass-0), var(--glass-0-clear) 38%),
      linear-gradient(to right, var(--glass-0), var(--glass-0-half) 26%, var(--glass-0-clear) 62%);
  }

  /* Without it the field takes the color of the poster, and the ring of a test card stands in for the picture. */
  .ring {
    position: absolute;
    top: -8rem;
    right: -6rem;
    width: 42rem;
    aspect-ratio: 1;
    border-radius: 50%;
    border: 4.25rem solid var(--lit);
    opacity: 0.7;
  }
  /* Buttons on a colored field take their ground from it. */
  .by-poster,
  .by-none {
    --glass-2: var(--line-1);
    --glass-3: var(--line-2);
  }
  /* tokens-ok: the poster's own color, given by the server, thinned with the glass until words can stand on it */
  @supports (color: color-mix(in oklab, white, black)) /* tokens-ok */ {
    .by-poster {
      --field: color-mix(in oklab, var(--tone, var(--wash)) 30%, var(--glass-0)); /* tokens-ok */
    }
    .by-poster .art {
      background: var(--field);
    }
    .by-poster .ring {
      border-color: color-mix(in oklab, var(--tone, var(--lit)) 46%, var(--glass-0)); /* tokens-ok */
    }
  }
  .stand {
    position: absolute;
    top: var(--s32);
    right: calc(var(--gutter) + 5rem);
    width: 15rem;
  }

  .name {
    display: grid;
    gap: var(--s12);
  }
  h1 {
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
    padding-bottom: 0.08em;
  }
  .tape {
    width: 3rem;
    height: 1.125rem;
    margin-bottom: var(--s4);
    background: var(--mark);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem var(--s16);
    min-height: var(--t-label-l);
  }
  .rate {
    display: inline-flex;
    align-items: center;
    gap: 0.3125rem;
  }
  .facts a {
    text-decoration: underline;
    text-decoration-color: var(--line-2);
    text-decoration-thickness: 1px;
    text-underline-offset: 0.25em;
  }
  .facts a:hover {
    text-decoration-color: currentColor;
  }
  .kept {
    width: 9rem;
  }

  .rest {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
  }
  .plot {
    display: grid;
    justify-items: start;
    gap: var(--s4);
  }
  .plot.late {
    min-height: calc(4 * var(--t-body-l));
  }
  .plot p {
    text-wrap: pretty;
  }
  .plot p:not(.whole) {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
  }
  .plot button {
    min-height: 1.75rem;
    text-decoration: underline;
    text-decoration-color: var(--line-2);
    text-underline-offset: 0.25em;
  }
  .wait {
    display: grid !important;
    width: 100%;
  }
  .wait span {
    height: 0.72em;
    margin-block: calc((var(--t-body-l) - 0.72em) / 2);
    border-radius: 2px;
    background: var(--glass-3);
    opacity: 0.6;
  }
  .wait span:last-child {
    width: 60%;
  }

  .tv .facts a {
    text-decoration: none;
  }
  .tv {
    --text: 36rem;
    min-height: 25rem;
    padding-top: var(--s24);
  }
  .tv .stand {
    top: var(--s24);
    right: calc(var(--gutter) + 3rem);
    width: 14rem;
  }

  /*
   * A phone: the picture across the top, the poster standing in its lower edge, and the words under them. With large text
   * the name has no room beside the poster and goes under it, and the picture grows with the window, not with the text.
   */
  .phone {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    align-content: flex-start;
    gap: var(--s16);
    min-height: 0;
    margin-bottom: var(--s24);
    padding: min(7.5rem, 40vw) var(--gutter) 0;
  }
  .phone.by-none {
    padding-top: min(var(--s72), 24vw);
  }
  .phone .art {
    inset: 0 0 auto;
    width: auto;
    height: min(13rem, 70vw);
  }
  .phone.by-wide .art::after {
    background: linear-gradient(to top, var(--glass-0), var(--glass-0-half) 26%, var(--glass-0-clear) 75%);
  }
  .phone .ring {
    top: -5rem;
    right: -7rem;
    width: 22rem;
    border-width: 2.25rem;
  }
  .phone .stand {
    position: static;
    width: min(7.5rem, 40vw);
  }
  .phone .name {
    flex: 1 1 8rem;
    min-width: 0;
    padding-bottom: var(--s4);
  }
  .phone .rest {
    flex-basis: 100%;
  }
  .phone h1 {
    -webkit-line-clamp: 5;
    line-clamp: 5;
  }
  @media (min-width: 640px) and (max-width: 999px) {
    .phone {
      padding-top: 12rem;
    }
    .phone .art {
      height: 21rem;
    }
    .phone .stand {
      width: 11rem;
    }
    .phone .rest {
      max-width: 40rem;
    }
  }
</style>
