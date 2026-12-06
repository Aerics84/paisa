package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/require"
)

type fileAPI struct {
	name, extension string
	get, delete     func(string, *config.Store) string
}

var fileAPIs = []fileAPI{
	{"ledger", ".ledger",
		func(name string, store *config.Store) string { return GetFile(LedgerFile{Name: name}, store).Message },
		func(name string, store *config.Store) string {
			return DeleteBackups(LedgerFile{Name: name}, store).Message
		}},
	{"sheet", ".paisa",
		func(name string, store *config.Store) string { return GetSheet(SheetFile{Name: name}, store).Message },
		func(name string, store *config.Store) string {
			return DeleteSheetBackups(SheetFile{Name: name}, store).Message
		}},
}

func configureEditor(t *testing.T, root string, readonly bool) *config.Store {
	t.Helper()
	content, err := json.Marshal(map[string]any{
		"journal_path":     filepath.Join(root, "main.ledger"),
		"sheets_directory": root,
		"db_path":          filepath.Join(root, "paisa.db"),
		"readonly":         readonly,
	})
	require.NoError(t, err)

	store := config.NewStore()
	require.NoError(t, store.Load(content, ""))
	return store
}

func writeEditorFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
}

func TestEditorRejectsTraversal(t *testing.T) {
	for _, api := range fileAPIs {
		t.Run(api.name, func(t *testing.T) {
			root := t.TempDir()
			base := filepath.Join(root, "journal")
			require.NoError(t, os.Mkdir(base, 0700))
			outside := filepath.Join(root, "secret"+api.extension)
			writeEditorFile(t, outside, "secret")
			writeEditorFile(t, outside+".backup.1", "backup")
			for _, readonly := range []bool{false, true} {
				store := configureEditor(t, base, readonly)
				for _, name := range []string{"../secret" + api.extension, "nested/../../secret" + api.extension} {
					for _, handler := range []func(string, *config.Store) string{api.get, api.delete} {
						require.Equal(t, "Invalid file name", handler(filepath.FromSlash(name), store))
					}
				}
			}
			content, err := os.ReadFile(outside)
			require.NoError(t, err)
			require.Equal(t, "secret", string(content))
			require.FileExists(t, outside+".backup.1")
		})
	}
}

func TestSortLedgerFilesPutsMainJournalFirst(t *testing.T) {
	files := []LedgerFile{
		{Name: "commodities.ledger"},
		{Name: "depots/ing.ledger"},
		{Name: "main.ledger"},
		{Name: "aaa.ledger"},
	}

	sortLedgerFiles(files, "main.ledger")

	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name)
	}
	require.Equal(t, []string{"main.ledger", "aaa.ledger", "commodities.ledger", "depots/ing.ledger"}, names)

	// A missing main journal must not disturb the deterministic order.
	files = []LedgerFile{{Name: "b.ledger"}, {Name: "a.ledger"}}
	sortLedgerFiles(files, "missing.ledger")
	require.Equal(t, "a.ledger", files[0].Name)
	require.Equal(t, "b.ledger", files[1].Name)
}

func TestGetFilesPutsConfiguredJournalFirst(t *testing.T) {
	root := t.TempDir()
	writeEditorFile(t, filepath.Join(root, "main.ledger"), "")
	writeEditorFile(t, filepath.Join(root, "aaa.ledger"), "")
	writeEditorFile(t, filepath.Join(root, "zzz", "old.ledger"), "")

	store := configureEditor(t, root, false)
	response := GetFiles(Deps{DB: openTestDB(t), Config: store})

	require.NotEmpty(t, response.Files)
	require.Equal(t, "main.ledger", response.Files[0].Name)
}

func TestSaveFileRejectsMismatchedExtension(t *testing.T) {
	base := t.TempDir()
	store := configureEditor(t, base, false)

	for _, name := range []string{"expenses", "expenses.txt"} {
		result := SaveFile(Deps{Config: store}, LedgerFile{Name: name, Content: ""})
		require.Equal(t, false, result.Saved)
		require.Equal(t, "File name must end with .ledger", result.Message)
	}
}

func TestValidateFileRejectsNestedTraversal(t *testing.T) {
	base := t.TempDir()
	store := configureEditor(t, base, false)

	errors, _, err := validateFile(LedgerFile{Name: "../outside.ledger", Content: ""}, store)
	require.Error(t, err)
	require.Len(t, errors, 1)
	require.Equal(t, "Invalid file name", errors[0].Message)
}

func TestCreateLedgerFileRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.ledger")
	require.NoError(t, os.WriteFile(path, []byte("existing"), 0600))

	err := createLedgerFile(path, "new", 0644)

	require.ErrorIs(t, err, os.ErrExist)
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "existing", string(content))
}

func TestCreateLedgerFileWritesContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.ledger")

	require.NoError(t, createLedgerFile(path, "2026/01/01 Opening\n", 0644))

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "2026/01/01 Opening\n", string(content))
}

func TestDeleteBackupsDoesNotExpandFilename(t *testing.T) {
	for _, api := range fileAPIs {
		t.Run(api.name, func(t *testing.T) {
			base := t.TempDir()
			store := configureEditor(t, base, false)
			name := "main[1]" + api.extension
			path := filepath.Join(base, name)
			writeEditorFile(t, path, "current")
			writeEditorFile(t, path+".backup.1", "previous")
			unrelated := filepath.Join(base, "main1"+api.extension+".backup.1")
			writeEditorFile(t, unrelated, "unrelated")

			api.delete(name, store)

			require.NoFileExists(t, path+".backup.1")
			require.FileExists(t, unrelated)
		})
	}
}

func TestPruneOldBackupsKeepsTodayAndBucketsOlderDays(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "main.ledger")
	cutoff := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		stamp string
		keep  bool
	}{
		{"2026-10-31-08-00-00.000", true},      // today: keep all
		{"2026-10-31-11-00-00.000", true},      // today: keep all
		{"2026-10-30-08-00-00.000", false},     // n=1: older same-day copy
		{"2026-10-30-12-00-00.000", true},      // n=1: newest of the day
		{"2026-10-24-08-00-00.000", false},     // n=7: older same-day copy
		{"2026-10-24-12-00-00.000", true},      // n=7: newest of the day
		{"2026-10-23-08-00-00.000", false},     // n=8: older copy in bucket 0
		{"2026-10-23-12-00-00.000", true},      // n=8: newest in bucket 0
		{"2026-10-17-12-00-00.000", false},     // n=14: older copy in bucket 0
		{"2026-10-16-08-00-00.000", false},     // n=15: older copy in bucket 1
		{"2026-10-16-12-00-00.000", true},      // n=15: newest in bucket 1
		{"2026-10-10-12-00-00.000", false},     // n=21: older copy in bucket 1
		{"2026-10-09-08-00-00.000", false},     // n=22: older copy in bucket 2
		{"2026-10-09-12-00-00.000", true},      // n=22: newest in bucket 2
		{"2026-10-03-12-00-00.000", false},     // n=28: older copy in bucket 2
		{"2026-10-02-08-00-00.000", false},     // n=29: older copy in bucket 3
		{"2026-10-02-12-00-00.000", true},      // n=29: newest in bucket 3
		{"2026-09-26-12-00-00.000", false},     // n=35: older copy in bucket 3
		{"2026-09-25-12-00-00.000", false},     // n=36: older than 35 days
		{"2020-01-01-00-00-00.000", false},     // old but fully valid timestamp
		{"2020-01-01-invalid-timestamp", true}, // malformed suffix: keep
		{"manual", true},                       // unparseable: keep
	}

	expected := []string{}
	for _, tc := range cases {
		path := journal + ".backup." + tc.stamp
		require.NoError(t, os.WriteFile(path, []byte("x"), 0644))
		if tc.keep {
			expected = append(expected, path)
		}
	}

	pruneOldBackups(journal, cutoff)

	matches, err := filepath.Glob(journal + ".backup.*")
	require.NoError(t, err)
	require.ElementsMatch(t, expected, matches)
}

func TestPruneOldBackupsUsesCalendarDatesAcrossTimeZones(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "main.ledger")
	loc := time.FixedZone("CET", 3600)
	cutoff := time.Date(2026, 10, 31, 23, 30, 0, 0, loc)

	write := func(stamp string) string {
		path := journal + ".backup." + stamp
		require.NoError(t, os.WriteFile(path, []byte("x"), 0644))
		return path
	}

	day7 := write("2026-10-24-12-00-00.000")      // calendar day 7
	day8Early := write("2026-10-23-00-05-00.000") // calendar day 8, ~8d23h before cutoff
	day8Late := write("2026-10-23-23-55-00.000")  // calendar day 8, ~7d23h before cutoff
	day14 := write("2026-10-17-12-00-00.000")     // calendar day 14, older in bucket 0

	pruneOldBackups(journal, cutoff)

	require.FileExists(t, day7)
	require.NoFileExists(t, day8Early)
	require.FileExists(t, day8Late)
	require.NoFileExists(t, day14)
}

func TestPruneOldBackupsHandlesDSTCalendarBoundaries(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("Europe/Berlin time zone data is unavailable")
	}
	dir := t.TempDir()
	journal := filepath.Join(dir, "main.ledger")
	cutoff := time.Date(2026, 10, 27, 0, 30, 0, 0, loc) // CET, after the DST change

	write := func(stamp string) string {
		path := journal + ".backup." + stamp
		require.NoError(t, os.WriteFile(path, []byte("x"), 0644))
		return path
	}

	day3 := write("2026-10-24-00-30-00.000") // CEST, calendar day 3
	day8 := write("2026-10-19-23-30-00.000") // CEST, calendar day 8
	day9 := write("2026-10-18-23-30-00.000") // CEST, same bucket, older

	pruneOldBackups(journal, cutoff)

	require.FileExists(t, day3)
	require.FileExists(t, day8)
	require.NoFileExists(t, day9)
}

func TestPruneOldBackupsDoesNotTouchOtherFiles(t *testing.T) {
	dir := t.TempDir()
	cutoff := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	journal := filepath.Join(dir, "main.ledger")
	other := filepath.Join(dir, "other.ledger")

	oldJournal := journal + ".backup.2026-01-01-00-00-00.000"
	oldOther := other + ".backup.2026-01-01-00-00-00.000"
	require.NoError(t, os.WriteFile(oldJournal, []byte("x"), 0644))
	require.NoError(t, os.WriteFile(oldOther, []byte("x"), 0644))

	pruneOldBackups(journal, cutoff)

	require.NoFileExists(t, oldJournal)
	require.FileExists(t, oldOther)
}
