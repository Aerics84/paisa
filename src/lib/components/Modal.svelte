<script lang="ts">
  import { t } from "$lib/i18n";
  import { tick } from "svelte";

  interface Props {
    active?: boolean;
    width?: string;
    bodyClass?: string;
    headerClass?: string;
    footerClass?: string;
    role?: string;
    ariaModal?: "true" | "false";
    ariaLabelledby?: string;
    ariaLabel?: string;
    ariaDescribedby?: string;
    dialogElement?: HTMLElement | null;
  }

  let {
    active = $bindable(false),
    width = "min(640px, 100vw)",
    bodyClass = "",
    headerClass = "",
    footerClass = "",
    role = "dialog",
    ariaModal = "true",
    ariaLabelledby = undefined,
    ariaLabel = undefined,
    ariaDescribedby = undefined,
    dialogElement = $bindable(null)
  }: Props = $props();

  let previouslyFocused: HTMLElement | null = null;

  function close(_e: unknown) {
    active = !active;
  }

  function focusableElements(): HTMLElement[] {
    if (!dialogElement) return [];
    return Array.from(
      dialogElement.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'
      )
    ).filter((element) => element.offsetParent !== null || element === document.activeElement);
  }

  function handleKeydown(event: KeyboardEvent) {
    if (!active) return;

    if (event.key === "Escape") {
      event.preventDefault();
      active = false;
      return;
    }
    if (event.key !== "Tab" || !dialogElement) return;

    const elements = focusableElements();
    if (elements.length === 0) {
      event.preventDefault();
      dialogElement.focus();
      return;
    }

    const first = elements[0];
    const last = elements[elements.length - 1];
    const current = document.activeElement;
    if (event.shiftKey && (current === first || current === dialogElement)) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && current === last) {
      event.preventDefault();
      first.focus();
    }
  }

  $effect(() => {
    if (active) {
      previouslyFocused = document.activeElement as HTMLElement | null;
      void tick().then(() => {
        dialogElement?.focus();
      });
    } else if (previouslyFocused) {
      previouslyFocused.focus?.();
      previouslyFocused = null;
    }
  });
</script>

<svelte:window onkeydown={handleKeydown} />

<div class="modal" class:is-active={active}>
  <div
    class="modal-background"
    role="button"
    tabindex="0"
    aria-label={$t("dialog.closeModal")}
    onclick={(e) => close(e)}
    onkeydown={(e) => (e.key === "Enter" || e.key === " ") && close(e)}
  ></div>
  <div
    class="modal-card"
    style:width
    {role}
    aria-modal={ariaModal}
    aria-labelledby={ariaLabelledby}
    aria-label={ariaLabel}
    aria-describedby={ariaDescribedby}
    tabindex="-1"
    bind:this={dialogElement}
  >
    <header class="modal-card-head {headerClass}">
      <!-- svelte-ignore slot_element_deprecated -->
      <slot name="head" {close} />
    </header>
    <section class="modal-card-body {bodyClass}">
      <!-- svelte-ignore slot_element_deprecated -->
      <slot name="body" />
    </section>
    <footer class="modal-card-foot {footerClass}">
      <!-- svelte-ignore slot_element_deprecated -->
      <slot name="foot" {close} />
    </footer>
  </div>
</div>
