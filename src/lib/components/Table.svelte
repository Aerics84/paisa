<script lang="ts">
  import { rem } from "$lib/utils";
  import { onDestroy, onMount } from "svelte";
  import { TabulatorFull as Tabulator, type ColumnDefinition } from "tabulator-tables";

  interface Props {
    data: any[];
    columns: ColumnDefinition[];
    tree?: boolean;
  }

  let { data, columns, tree = false }: Props = $props();

  let tableComponent: HTMLElement;
  let tabulator: Tabulator;

  $effect(() => {
    build();
  });

  async function build() {
    if (data.length === 0) {
      // Clearing the data must clear the rendered rows, otherwise stale rows
      // stay visible after a filter or account switch.
      tabulator?.setData([]);
      return;
    }

    if (tabulator) {
      // setData() performs a full re-render and re-runs the fitDataTable
      // layout. replaceData() keeps the current column widths, which leaves
      // the header too narrow once longer content arrives.
      tabulator.setData(data);
    } else {
      tabulator = new Tabulator(tableComponent, {
        dataTree: tree,
        dataTreeStartExpanded: [true, true, false],
        dataTreeBranchElement: false,
        dataTreeChildIndent: rem(30),
        dataTreeCollapseElement:
          "<span class='has-text-link icon is-small mr-3'><i class='fas fa-angle-up'></i></span>",
        dataTreeExpandElement:
          "<span class='has-text-link icon is-small mr-3'><i class='fas fa-angle-down'></i></span>",
        data: data,
        columns: columns,
        // fitDataTable measures the rendered cells. The virtual renderers only
        // mount the visible rows, so long account names further down the table
        // are never measured and the header columns stay too narrow.
        renderVertical: "basic",
        renderHorizontal: "basic",
        layout: "fitDataTable"
      });
    }
  }

  onMount(() => {
    build();
  });

  onDestroy(() => {
    tabulator?.destroy();
    tabulator = undefined;
  });
</script>

<div
  class="overflow-x-auto box px-0 py-0"
  style="max-width: 100%;"
  bind:this={tableComponent}
></div>

<style lang="scss">
  /* End the table box at the last real column instead of extending it with
     Tabulator's empty filler column and a trailing strip of background. */
  :global(.tabulator) {
    width: fit-content !important;
    max-width: 100%;
  }
  :global(.tabulator .tabulator-filler) {
    display: none !important;
  }
</style>
