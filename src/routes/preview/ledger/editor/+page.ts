import { redirect } from "@sveltejs/kit";
import { getEditorFiles } from "$lib/api/editor";
import type { PageLoad } from "./$types";

export const load: PageLoad = async ({ parent }) => {
  const { files } = await getEditorFiles();
  if (files.length > 0) {
    redirect(307, `/ledger/editor/${encodeURIComponent(files[0].name)}`);
  }

  // USER_CONFIG is populated by the parent layout load, which runs in
  // parallel unless awaited explicitly.
  await parent();
  return { journalName: USER_CONFIG.journal_path.split(/[/\\]/).pop() ?? "" };
};
