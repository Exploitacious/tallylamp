<script lang="ts">
  import Avatar from '../../frame/Avatar.svelte';
  import { session, type Profile } from '../../lib/api';
  import { Button, Icon } from '../../lib/ui';
  import Item from './Item.svelte';
  import { landing } from './landing';
  import PersonEditor from './PersonEditor.svelte';

  const people = $derived(session.boot?.profiles ?? []);
  /** What a child may see is chosen on the child; with no child yet, where one is added. */
  const kid = $derived(people.find((p) => p.kind === 'kid')?.id);
  let open = $state(false);
  let person = $state.raw<Profile>();
  const edit = (p: Profile | undefined) => {
    person = p;
    open = true;
  };
  const about = (p: Profile) =>
    [
      p.kind === 'kid'
        ? `Child. Allowed content: ${p.sees === 'family' ? 'all except adult content' : 'children and family titles'}`
        : 'Adult',
      p.hasPin ? 'PIN set' : '',
    ]
      .filter(Boolean)
      .join(', ');
</script>

<section>
  <Item id="people">
    <ul data-nav="list">
      {#each people as p (p.id)}
        <li>
          <button type="button" onclick={() => edit(p)} {@attach landing(p.id === kid ? 'reach' : '')}>
            <Avatar profile={{ name: p.name, color: p.color }} size={2.75} />
            <span class="words">
              <span class="t-label cut-2">{p.name}{p.id === session.profile?.id ? ', you' : ''}</span>
              <span class="t-small ink-2">{about(p)}</span>
            </span>
            <span class="on ink-2"><Icon name="right" size={1.25} /></span>
          </button>
        </li>
      {/each}
    </ul>
  </Item>
  <Item id="add">
    <Button icon="plus" onclick={() => edit(undefined)}>Add profile</Button>
  </Item>
</section>
<PersonEditor bind:open {person} />

<style>
  ul {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
  button {
    display: flex;
    align-items: center;
    gap: var(--s16);
    width: calc(100% + 2 * var(--s12));
    margin-inline: calc(-1 * var(--s12));
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
    text-align: left;
    overflow-wrap: anywhere;
  }
  /* Large text on a phone: the name has the room of the arrow. */
  @media (max-width: 18rem) {
    button {
      gap: var(--s8);
    }
    .on {
      display: none;
    }
  }
  @media (hover: hover) {
    li button:hover {
      background: var(--glass-1);
    }
  }
</style>
