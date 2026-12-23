<script lang="ts">
  import { house, session } from '../lib/api';
  import { giveBack } from '../lib/house/taken';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { Button, IconButton, Lamp, menu } from '../lib/ui';

  // Who else has this on. Nobody: no button.
  const others = $derived.by(() => {
    const line = house.line.card && house.line.card.key === player.card?.key ? (house.line.viewers ?? []) : [];
    const me = session.screen?.id;
    const seen = new Set<string>();
    return [...line, ...(player.session?.with ?? [])].filter((v) => {
      const id = v.screen || v.where || v.name;
      if (!id || id === me || seen.has(id)) return false;
      seen.add(id);
      return true;
    });
  });
</script>

{#if house.line.mine && house.line.taken?.waiting}
  <!-- Somebody stands in front of the TV this was taken from. -->
  {#if look.frame !== 'phone'}<span class="waits t-label">
      <Lamp state="asking" size={0.75} /><span class="cut">{house.line.taken.say}</span>
    </span>{/if}
  <Button size="s" kind="over" aria-label="{house.line.taken.say}. Give it back" onclick={() => void giveBack()}>
    <span class="back">
      {#if look.frame === 'phone'}<Lamp state="asking" size={0.75} />{/if}Give it back
    </span>
  </Button>
{/if}
{#if others.length}
  <span class="who">
    <IconButton
      icon="people"
      label={others.length === 1 ? '1 other watching' : `${others.length} others watching`}
      kind="bare"
      onclick={(e) =>
        menu.open(
          others.map((v) => ({
            label: v.name || v.where,
            icon: v.external ? ('tv' as const) : ('person' as const),
            note: v.name && v.where && v.name !== v.where ? `On ${v.where}` : v.external ? 'Another app' : undefined,
            run: () => undefined,
          })),
          { at: e.currentTarget, title: 'Also watching' },
        )}
    />
    <span class="n t-small num" aria-hidden="true">{others.length}</span>
  </span>
{/if}

<style>
  .who {
    position: relative;
    display: inline-grid;
  }
  .waits {
    display: flex;
    align-items: center;
    gap: var(--s8);
    min-width: 0;
    padding-left: var(--s12);
  }
  .back {
    display: flex;
    align-items: center;
    gap: var(--s8);
    white-space: nowrap;
  }
  .n {
    position: absolute;
    right: 0.125rem;
    bottom: 0.125rem;
    min-width: 1rem;
    border-radius: 4px;
    background: var(--over-ink);
    color: var(--over-solid);
    text-align: center;
    font-weight: 640;
    pointer-events: none;
  }
</style>
