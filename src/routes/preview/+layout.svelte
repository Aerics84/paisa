<script lang="ts">
  import { afterNavigate, beforeNavigate } from "$app/navigation";
  import { onDestroy, onMount } from "svelte";
  import { followCursor, delegate, hideAll, type Instance } from "tippy.js";
  import _ from "lodash";
  import Spinner from "$lib/components/Spinner.svelte";
  import PreviewNavbar from "$lib/components/PreviewNavbar.svelte";
  import GlobalConfirmDialog from "$lib/components/GlobalConfirmDialog.svelte";
  import { willClearTippy, willRefresh } from "../../store";

  let { children } = $props();

  let tippyInstances: Instance[] = [];

  function clearTippy() {
    hideAll();
    for (const instance of tippyInstances) {
      instance.destroy();
    }
    tippyInstances = [];
  }

  let sidebarOpen = $state(false);

  $effect(() => {
    if (typeof document === "undefined") return;
    document.body.style.overflow = sidebarOpen ? "hidden" : "";
  });

  onDestroy(() => {
    if (typeof document !== "undefined") {
      document.body.style.overflow = "";
    }
  });

  onMount(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
      return;
    }

    const query = window.matchMedia("(max-width: 1087px)");
    const handleBreakpointChange = (event: MediaQueryListEvent) => {
      if (!event.matches) {
        sidebarOpen = false;
      }
    };

    query.addEventListener("change", handleBreakpointChange);
    return () => query.removeEventListener("change", handleBreakpointChange);
  });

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

  function prefixInternalLinks() {
    for (const anchor of document.querySelectorAll<HTMLAnchorElement>('a[href^="/"]')) {
      const href = anchor.getAttribute("href");
      if (
        !href ||
        href.startsWith("/preview") ||
        href.startsWith("/api/") ||
        href.startsWith("//") ||
        anchor.dataset.noPreviewPrefix === "true" ||
        anchor.target === "_blank"
      ) {
        continue;
      }

      anchor.setAttribute("href", `/preview${href}`);
    }
  }

  function refreshEnhancements() {
    setupTippy();
    prefixInternalLinks();
  }

  // Tables and charts add links after the initial navigation. Observe the DOM
  // so those links still stay inside the preview shell.
  $effect(() => {
    if (typeof document === "undefined") {
      return;
    }
    const observer = new MutationObserver(() => prefixInternalLinks());
    observer.observe(document.body, { childList: true, subtree: true });
    return () => observer.disconnect();
  });

  willClearTippy.subscribe(clearTippy);
  beforeNavigate(clearTippy);
  willRefresh.subscribe(() => {
    clearTippy();
    refreshEnhancements();
  });

  afterNavigate(() => {
    refreshEnhancements();
  });
</script>

{#key $willRefresh}
  <div class="paisa-app-frame">
    <PreviewNavbar bind:sidebarOpen />

    <div class="paisa-shell-content" inert={sidebarOpen}>
      <Spinner>
        {@render children()}
      </Spinner>
    </div>
  </div>
{/key}

<GlobalConfirmDialog />
