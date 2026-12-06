<script lang="ts">
  import * as d3 from "d3";
  import type { Action } from "svelte/action";
  import { t } from "$lib/i18n";
  import type { Legend } from "$lib/utils";

  interface Props {
    clazz?: string;
    legends: Legend[];
    multiple?: boolean;
    onSelectAll?: (selected: boolean) => void;
  }

  let { clazz = "", legends, multiple = false, onSelectAll }: Props = $props();

  const textureScale = 14;
  const texture: Action<SVGSVGElement, { texture: any }> = (element, props) => {
    const svg = d3.select(element);
    svg.call(props.texture);
    svg
      .append("rect")
      .attr("x", 0)
      .attr("y", 0)
      .attr("height", textureScale)
      .attr("width", textureScale)
      .attr("fill", props.texture.url());

    return {};
  };

  let selectedLegend: Legend | null = $state(null);
  // The legends are mutated in place by the chart owners, so bump a version
  // after every interaction to re-evaluate the derived button states.
  let version = $state(0);

  const allSelected = $derived.by(() => {
    const _version = version;
    return legends.length > 0 && legends.every((legend) => legend.selected !== false);
  });
  const noneSelected = $derived.by(() => {
    const _version = version;
    return legends.length > 0 && legends.every((legend) => legend.selected === false);
  });

  function onClick(legend: Legend) {
    if (!legend.onClick) {
      return;
    }

    legend.onClick(legend);
    version++;

    if (multiple) {
      return;
    }

    if (selectedLegend == legend) {
      // toggle
      legend.selected = false;
      selectedLegend = null;
    } else {
      selectedLegend && (selectedLegend.selected = false);
      legend.selected = true;
      selectedLegend = legend;
    }
  }

  function selectAll(selected: boolean) {
    onSelectAll?.(selected);
    version++;
  }
</script>

<div class="flex flex-wrap justify-start gap-x-4 gap-y-2 min-w-0 {clazz}">
  {#if multiple && onSelectAll && legends.length > 0}
    <div class="buttons has-addons mb-0 flex-nowrap">
      <button
        class="button is-small mb-0"
        disabled={allSelected}
        onclick={() => selectAll(true)}
        type="button"
      >
        {$t("common.all")}
      </button>
      <button
        class="button is-small mb-0"
        disabled={noneSelected}
        onclick={() => selectAll(false)}
        type="button"
      >
        {$t("common.none")}
      </button>
    </div>
  {/if}
  {#each legends as legend}
    {#if legend.onClick}
      <button
        class="legend-box legend-box-button flex flex-col p-1.5 gap-2 cursor-pointer shrink-0"
        class:selected={!multiple && selectedLegend == legend}
        class:deselected={multiple && legend.selected === false}
        aria-pressed={multiple ? legend.selected !== false : undefined}
        onclick={() => onClick(legend)}
        type="button"
      >
        {#if legend.texture}
          <svg
            use:texture={{ texture: legend.texture }}
            class="self-center"
            height="1rem"
            width="1rem"
            viewBox="0 0 {textureScale} {textureScale}"
          ></svg>
        {:else if legend.shape == "square"}
          <div
            class="self-center"
            style="background-color: {legend.color}; height: 1rem; width: 1rem;"
          ></div>
        {:else if legend.shape == "line"}
          <div
            class="self-center"
            style="border-top: 3px solid {legend.color}; height: 0.1rem; width: 2rem;"
          ></div>
        {/if}
        <div
          class="legend-label whitespace-pre-wrap break-words is-size-6-5 has-text-grey custom-icon"
        >
          {legend.label}
        </div>
      </button>
    {:else}
      <div
        class="flex flex-col p-1.5 gap-2 legend-box shrink-0"
        class:selected={selectedLegend == legend}
      >
        {#if legend.texture}
          <svg
            use:texture={{ texture: legend.texture }}
            class="self-center"
            height="1rem"
            width="1rem"
            viewBox="0 0 {textureScale} {textureScale}"
          ></svg>
        {:else if legend.shape == "square"}
          <div
            class="self-center"
            style="background-color: {legend.color}; height: 1rem; width: 1rem;"
          ></div>
        {:else if legend.shape == "line"}
          <div
            class="self-center"
            style="border-top: 3px solid {legend.color}; height: 0.1rem; width: 2rem;"
          ></div>
        {/if}
        <div
          class="legend-label whitespace-pre-wrap break-words is-size-6-5 has-text-grey custom-icon"
        >
          {legend.label}
        </div>
      </div>
    {/if}
  {/each}
</div>

<style lang="scss">
  .legend-box-button {
    background: none;
    border: none;
  }

  .deselected {
    opacity: 0.35;
  }

  .deselected .legend-label {
    text-decoration: line-through;
  }
</style>
