<script lang="ts">
  import dayjs from "dayjs";
  import _ from "lodash";
  import { tick } from "svelte";

  import Modal from "$lib/components/Modal.svelte";
  import SelectOrInput from "$lib/components/SelectOrInput.svelte";
  import {
    activePostings,
    imbalance,
    parseStoredEntry,
    renderEntry,
    validateEntry,
    type Entry,
    type EntryPosting,
    type Flavor
  } from "$lib/entry";
  import { t } from "$lib/i18n";

  interface Props {
    open?: boolean;
    accounts?: string[];
    payees?: string[];
    commodities?: string[];
    fileName?: string;
    onadd?: (text: string) => void;
  }

  let {
    open = $bindable(false),
    accounts = [],
    payees = [],
    commodities = [],
    fileName = "",
    onadd
  }: Props = $props();

  const id = _.uniqueId("add-entry-");
  const configuredCli = typeof USER_CONFIG !== "undefined" ? USER_CONFIG.ledger_cli : undefined;
  const flavor: Flavor = ["hledger", "beancount"].includes(configuredCli ?? "")
    ? (configuredCli as Flavor)
    : "ledger";

  function defaultCommodity() {
    return (typeof USER_CONFIG !== "undefined" && USER_CONFIG.default_currency) || "";
  }

  function emptyPosting(): EntryPosting {
    return { account: "", amount: "", commodity: defaultCommodity() };
  }

  function emptyEntry(): Entry {
    return {
      date: dayjs().format("YYYY-MM-DD"),
      status: flavor === "beancount" ? "*" : "",
      payee: "",
      note: "",
      postings: [emptyPosting(), emptyPosting()]
    };
  }

  // Remember the last entry per journal, so instances sharing an origin
  // (e.g. behind one reverse proxy) don't prefill each other's entries.
  const storageKey = `paisa.addEntry.last:${typeof USER_CONFIG !== "undefined" ? USER_CONFIG.journal_path : ""}`;

  function loadLastEntry(): Entry | null {
    try {
      return parseStoredEntry(localStorage.getItem(storageKey));
    } catch {
      return null;
    }
  }

  function saveLastEntry(entry: Entry) {
    try {
      localStorage.setItem(storageKey, JSON.stringify(entry));
    } catch {
      // storage unavailable (private window, blocked site data)
    }
  }

  // Prefill with the last entry added from this browser, including its date.
  function prefillFrom(last: Entry): Entry {
    const postings = _.cloneDeep(last.postings);
    while (postings.length < 2) postings.push(emptyPosting());
    return {
      ...last,
      date: last.date || dayjs().format("YYYY-MM-DD"),
      status: flavor === "beancount" && last.status === "" ? "*" : last.status,
      postings
    };
  }

  const accountOptions = $derived(_.sortBy(_.uniq(_.compact(accounts))));
  const commodityOptions = $derived(
    _.sortBy(_.uniq(_.compact([...commodities, defaultCommodity()])))
  );

  let entry = $state<Entry>(emptyEntry());
  let prefilled = $state(false);
  // Bumped whenever the form is reset, so the pickers drop their state.
  let formVersion = $state(0);
  let payeeInput = $state<HTMLInputElement>();

  function reset(next: Entry, isPrefilled: boolean) {
    entry = next;
    prefilled = isPrefilled;
    formVersion++;
  }

  let wasOpen = false;
  $effect(() => {
    if (open !== wasOpen) {
      wasOpen = open;
      if (open) {
        const last = loadLastEntry();
        reset(last ? prefillFrom(last) : emptyEntry(), !!last);
        void tick().then(() => payeeInput?.focus());
      }
    }
  });

  const errors = $derived(validateEntry(entry, flavor));
  const touched = $derived(
    !_.isEmpty(_.trim(entry.payee)) || activePostings(entry).length > 0 || !_.isEmpty(entry.note)
  );
  const preview = $derived(renderEntry(entry, flavor));
  const blankIndex = $derived(
    _.findIndex(
      entry.postings,
      (posting) => !_.isEmpty(_.trim(posting.account)) && _.isEmpty(_.trim(posting.amount))
    )
  );
  const autoBalance = $derived(
    _.toPairs(imbalance(entry)).filter(([, sum]) => Math.abs(sum) > 1e-9)
  );

  function addPosting() {
    entry.postings = [...entry.postings, emptyPosting()];
  }

  function removePosting(index: number) {
    entry.postings = entry.postings.filter((_posting, i) => i !== index);
  }

  function submit(close: (event: unknown) => void, event: Event) {
    if (!_.isEmpty(errors)) return;
    saveLastEntry(entry);
    onadd?.(preview);
    close(event);
  }

  function formatAmount(sum: number) {
    return _.round(-sum, 8).toString();
  }
</script>

<Modal bind:active={open} width="min(760px, 100vw)">
  <svelte:fragment slot="head" let:close>
    <p class="modal-card-title">
      {$t("ledger.entry.add")}
      {#if fileName}
        <span class="is-size-6 has-text-grey ml-2">
          {$t("ledger.entry.toFile", { name: fileName })}
        </span>
      {/if}
    </p>
    <button class="delete" aria-label={$t("dialog.closeModal")} onclick={(e) => close(e)}></button>
  </svelte:fragment>

  <div slot="body">
    <datalist id="{id}-payees">
      {#each payees as payee}
        <option value={payee}></option>
      {/each}
    </datalist>

    {#if prefilled}
      <div class="notification is-info is-light py-2 px-3 is-size-7 mb-3">
        {$t("ledger.entry.prefilled")}
        <button
          class="button is-small is-ghost p-0 ml-1"
          onclick={() => reset(emptyEntry(), false)}
          type="button"
        >
          {$t("ledger.entry.startBlank")}
        </button>
      </div>
    {/if}

    <div class="columns is-mobile mb-0">
      <div class="column is-narrow">
        <div class="field">
          <label class="label is-small" for="{id}-date">{$t("ledger.entry.date")}</label>
          <div class="control">
            <input id="{id}-date" class="input is-small" type="date" bind:value={entry.date} />
          </div>
        </div>
      </div>
      <div class="column is-narrow">
        <div class="field">
          <label class="label is-small" for="{id}-status">{$t("ledger.entry.status")}</label>
          <div class="control">
            <div class="select is-small">
              <select id="{id}-status" bind:value={entry.status}>
                {#if flavor !== "beancount"}
                  <option value="">{$t("ledger.entry.statusNone")}</option>
                {/if}
                <option value="*">{$t("ledger.entry.statusCleared")}</option>
                <option value="!">{$t("ledger.entry.statusPending")}</option>
              </select>
            </div>
          </div>
        </div>
      </div>
      <div class="column">
        <div class="field">
          <label class="label is-small" for="{id}-payee">{$t("ledger.entry.payee")}</label>
          <div class="control">
            <input
              id="{id}-payee"
              class="input is-small"
              type="text"
              list="{id}-payees"
              placeholder={$t("ledger.entry.payeePlaceholder")}
              autocomplete="off"
              bind:this={payeeInput}
              bind:value={entry.payee}
            />
          </div>
        </div>
      </div>
    </div>

    <div class="field">
      <span class="label is-small">{$t("ledger.entry.postings")}</span>
      <div>
        {#key formVersion}
          {#each entry.postings as posting, i}
            <div class="field has-addons mb-2">
              <div class="control is-expanded">
                <SelectOrInput
                  options={accountOptions}
                  placeholder={$t("ledger.entry.selectAccount")}
                  newLabel={$t("ledger.entry.newOption")}
                  newPlaceholder={i == 0
                    ? $t("ledger.entry.newAccountPlaceholder")
                    : $t("ledger.entry.newAccountPlaceholderSecond")}
                  ariaLabel={$t("ledger.entry.accountLabel", { row: i + 1 })}
                  bind:value={posting.account}
                />
              </div>
              <div class="control" style="width: 9rem">
                <input
                  class="input is-small has-text-right"
                  type="text"
                  inputmode="decimal"
                  placeholder={i == blankIndex && autoBalance.length == 1
                    ? formatAmount(autoBalance[0][1])
                    : $t("ledger.entry.amount")}
                  aria-label={$t("ledger.entry.amountLabel", { row: i + 1 })}
                  bind:value={posting.amount}
                />
              </div>
              <div class="control" style="width: 7rem">
                <SelectOrInput
                  options={commodityOptions}
                  placeholder="—"
                  newLabel={$t("ledger.entry.newOption")}
                  newPlaceholder={$t("ledger.entry.newCommodityPlaceholder")}
                  ariaLabel={$t("ledger.entry.commodityLabel", { row: i + 1 })}
                  bind:value={posting.commodity}
                />
              </div>
              <div class="control">
                <button
                  class="button is-small"
                  title={$t("ledger.entry.removePosting")}
                  disabled={entry.postings.length <= 2}
                  onclick={() => removePosting(i)}
                  type="button"
                >
                  <span class="icon is-small"><i class="fas fa-trash-can"></i></span>
                </button>
              </div>
            </div>
          {/each}
        {/key}
      </div>
      <div class="is-flex is-align-items-center is-justify-content-space-between">
        <button class="button is-small is-light" onclick={addPosting} type="button">
          <span class="icon is-small"><i class="fas fa-plus"></i></span>
          <span>{$t("ledger.entry.addPosting")}</span>
        </button>
        <p class="help mt-0">{$t("ledger.entry.balanceHint")}</p>
      </div>
    </div>

    <div class="field">
      <label class="label is-small" for="{id}-note">
        {$t("ledger.entry.note")}
        <span class="has-text-grey">{$t("ledger.entry.optional")}</span>
      </label>
      <div class="control">
        <input
          id="{id}-note"
          class="input is-small"
          type="text"
          placeholder={$t("ledger.entry.notePlaceholder")}
          bind:value={entry.note}
        />
      </div>
    </div>

    <div class="field">
      <span class="label is-small">{$t("ledger.entry.preview")}</span>
      <pre class="p-3 is-size-7 add-entry-preview">{preview}</pre>
      {#if touched && errors.length > 0}
        {#each errors as error}
          <p class="help is-danger">{$t(error.key, error.params)}</p>
        {/each}
      {/if}
    </div>
  </div>

  <svelte:fragment slot="foot" let:close>
    <button
      class="button is-success"
      disabled={errors.length > 0}
      onclick={(e) => submit(close, e)}
      type="button"
    >
      {$t("ledger.entry.addToEditor")}
    </button>
    <button class="button" onclick={(e) => close(e)} type="button">{$t("common.cancel")}</button>
  </svelte:fragment>
</Modal>

<style>
  .add-entry-preview {
    white-space: pre;
    overflow-x: auto;
    min-height: 4.5rem;
  }
</style>
