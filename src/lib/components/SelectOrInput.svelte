<script lang="ts">
  import _ from "lodash";
  import { tick } from "svelte";

  interface Props {
    value?: string;
    options?: string[];
    placeholder?: string;
    newLabel?: string;
    newPlaceholder?: string;
    ariaLabel?: string;
  }

  // A dropdown of known values with a "+ New…" option that switches to a
  // free text input. Leaving the input empty (or picking a known value from
  // its suggestions) switches back to the dropdown.
  let {
    value = $bindable(""),
    options = [],
    placeholder = "Select",
    newLabel = "+ New…",
    newPlaceholder = "",
    ariaLabel = ""
  }: Props = $props();

  const NEW = "\u0000new";
  const listId = _.uniqueId("select-or-input-");

  let custom = $state(false);
  let input = $state<HTMLInputElement>();

  // A value that is not one of the options (e.g. restored from a previous
  // entry) can only be shown in the text input.
  $effect(() => {
    if (!_.isEmpty(value) && !options.includes(value)) {
      custom = true;
    }
  });

  async function onSelect(event: Event) {
    const selected = (event.target as HTMLSelectElement).value;
    if (selected === NEW) {
      custom = true;
      value = "";
      await tick();
      input?.focus();
    } else {
      value = selected;
    }
  }

  function onCommit() {
    value = _.trim(value);
    if (_.isEmpty(value) || options.includes(value)) {
      custom = false;
    }
  }
</script>

{#if custom}
  <input
    class="input is-small"
    type="text"
    list={listId}
    autocomplete="off"
    placeholder={newPlaceholder}
    aria-label={ariaLabel}
    bind:this={input}
    bind:value
    onchange={onCommit}
    onblur={onCommit}
  />
  <datalist id={listId}>
    {#each options as option}
      <option value={option}></option>
    {/each}
  </datalist>
{:else}
  <div class="select is-small is-fullwidth">
    <select aria-label={ariaLabel} {value} onchange={onSelect}>
      <option value="" disabled selected={_.isEmpty(value)}>{placeholder}</option>
      {#each options as option}
        <option value={option}>{option}</option>
      {/each}
      <option value={NEW}>{newLabel}</option>
    </select>
  </div>
{/if}
