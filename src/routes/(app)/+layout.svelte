<script lang="ts">
  import { afterNavigate, beforeNavigate } from "$app/navigation";
  import { onDestroy, onMount } from "svelte";
  import { followCursor, delegate, hideAll, type Instance } from "tippy.js";
  import _ from "lodash";
  import Spinner from "$lib/components/Spinner.svelte";
  import Navbar from "$lib/components/Navbar.svelte";
  import GlobalConfirmDialog from "$lib/components/GlobalConfirmDialog.svelte";
  import { readonly } from "../../persisted_store";
  import { t } from "$lib/i18n";
  import { willClearTippy, willRefresh } from "../../store";
  import { checkPriceUpdate, stopPriceUpdateWatcher } from "$lib/price_update";

  let isBurger: boolean = null;

  onMount(() => {
    void checkPriceUpdate();
  });
  onDestroy(stopPriceUpdateWatcher);

  let tippyInstances: Instance[] = [];

  function clearTippy() {
    hideAll();
    for (const instance of tippyInstances) {
      instance.destroy();
    }
    tippyInstances = [];
  }

  function setupTippy() {
    tippyInstances.push(
      ...delegate("body", {
        target: "[data-tippy-content]",
        theme: "light",
        onShow: (instance) => {
          const content = instance.reference.getAttribute("data-tippy-content");
          if (!_.isEmpty(content)) {
            instance.setContent(content);
          } else {
            return false;
          }
        },
        maxWidth: "none",
        delay: 0,
        allowHTML: true,
        followCursor: true,
        popperOptions: {
          modifiers: [
            {
              name: "flip",
              options: {
                fallbackPlacements: ["auto"]
              }
            }
          ]
        },
        plugins: [followCursor]
      })
    );
  }

  willClearTippy.subscribe(clearTippy);
  beforeNavigate(clearTippy);
  willRefresh.subscribe(() => {
    clearTippy();
    setupTippy();
  });

  afterNavigate(() => {
    isBurger = null;
    setupTippy();
  });
</script>

{#if $readonly}
  <div class="notification is-warning m-3">{$t("settings.readonlyNotice")}</div>
{/if}

{#key $willRefresh}
  <Navbar bind:isBurger />

  <Spinner>
    <slot />
  </Spinner>
{/key}

<GlobalConfirmDialog />
