<script lang="ts">
  import { goto } from "$app/navigation";
  import { saveEditorFile } from "$lib/api/editor";
  import { t } from "$lib/i18n";
  import type { PageData } from "./$types";

  let { data }: { data: PageData } = $props();

  const readonly = USER_CONFIG.readonly;
  let creating = $state(false);
  let error = $state("");

  async function createJournal() {
    if (readonly) return;

    creating = true;
    error = "";
    try {
      const { saved, message } = await saveEditorFile(
        { name: data.journalName, content: "", operation: "create" },
        { background: true }
      );
      if (saved) {
        await goto(`/ledger/editor/${encodeURIComponent(data.journalName)}`);
      } else {
        error = message || $t("ledger.createJournalFailed");
      }
    } catch {
      error = $t("ledger.createJournalFailed");
    } finally {
      creating = false;
    }
  }
</script>

<section class="section">
  <div class="container is-fluid">
    <div class="box p-5">
      <h1 class="title is-4">{$t("ledger.noJournalTitle")}</h1>
      <p class="mb-4">{$t("ledger.noJournalDescription", { name: data.journalName })}</p>

      {#if readonly}
        <p class="help">{$t("ledger.createJournalReadonly")}</p>
      {:else}
        <button class="button is-link" disabled={creating} onclick={createJournal}>
          {$t("ledger.createJournal", { name: data.journalName })}
        </button>
      {/if}

      {#if error}
        <p class="help is-danger mt-3" role="alert">{error}</p>
      {/if}
    </div>
  </div>
</section>
