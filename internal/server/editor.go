package server

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"os"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/bmatcuk/doublestar/v4"
	log "github.com/sirupsen/logrus"
)

type LedgerFile struct {
	Name      string   `json:"name"`
	Content   string   `json:"content"`
	Versions  []string `json:"versions"`
	Operation string   `json:"operation"`
}

func GetFiles(deps Deps) EditorFilesResponse {
	db := deps.DB
	var accounts []string
	var payees []string
	var commodities []string
	db.Model(&posting.Posting{}).Distinct().Order("account").Pluck("Account", &accounts)
	db.Model(&posting.Posting{}).Distinct().Order("payee").Pluck("Payee", &payees)
	db.Model(&posting.Posting{}).Distinct().Order("commodity").Pluck("Commodity", &commodities)

	path := deps.Config.JournalPath()

	files := []LedgerFile{}
	dir := filepath.Dir(path)
	paths, _ := doublestar.FilepathGlob(dir + "/**/*" + filepath.Ext(path))

	// The configured journal file is the entry point for the editor. Keep it
	// first so the slug-less /ledger/editor redirect opens main.ledger instead
	// of whichever file happens to sort first (for example commodities.ledger).
	// Do not reuse `path` as the loop variable: it is needed after the loop.
	mainName := filepath.ToSlash(filepath.Base(path))
	for _, journalPath := range paths {
		file, err := readLedgerFileWithVersions(dir, journalPath)
		if err != nil {
			log.Warnf("Skipping unreadable ledger file %s: %v", journalPath, err)
			continue
		}
		files = append(files, *file)
	}

	sortLedgerFiles(files, mainName)

	return EditorFilesResponse{
		Files:       files,
		Accounts:    nonNilSlice(accounts),
		Payees:      nonNilSlice(payees),
		Commodities: nonNilSlice(commodities),
	}
}

func sortLedgerFiles(files []LedgerFile, mainName string) {
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].Name == mainName {
			return true
		}
		if files[j].Name == mainName {
			return false
		}
		return files[i].Name < files[j].Name
	})
}

func GetFile(file LedgerFile, store *config.Store) EditorFileResponse {
	path := store.JournalPath()
	dir := filepath.Dir(path)
	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil {
		return EditorFileResponse{Message: "Invalid file name"}
	}
	content, err := readLedgerFile(dir, filePath)
	if err != nil {
		return EditorFileResponse{Message: "Failed to read file: " + err.Error()}
	}
	return EditorFileResponse{File: content}
}

// pruneOldBackups keeps every backup from the cutoff day, the newest backup
// per calendar day for the previous seven days, and the newest backup per
// seven-day bucket for the four weeks before that. Backup names embed a
// sortable timestamp.
func pruneOldBackups(filePath string, cutoff time.Time) {
	backups := utils.Glob(filePath, ".backup.*")
	prefix := filepath.Base(filePath) + ".backup."
	keep := map[string]bool{}
	latestByDay := map[string]string{}
	latestByBucket := map[int]string{}

	for _, backup := range backups {
		name := filepath.Base(backup)
		if !strings.HasPrefix(name, prefix) {
			keep[backup] = true
			continue
		}

		suffix := strings.TrimPrefix(name, prefix)
		parsed, err := time.ParseInLocation("2006-01-02-15-04-05.000", suffix, cutoff.Location())
		if err != nil {
			keep[backup] = true
			continue
		}

		offset := int(calendarDay(cutoff).Sub(calendarDay(parsed)).Hours() / 24)
		switch {
		case offset <= 0:
			keep[backup] = true
		case offset <= 7:
			day := parsed.Format("2006-01-02")
			if current, ok := latestByDay[day]; !ok || backup > current {
				latestByDay[day] = backup
			}
		case offset <= 35:
			bucket := (offset - 8) / 7
			if current, ok := latestByBucket[bucket]; !ok || backup > current {
				latestByBucket[bucket] = backup
			}
		}
	}

	for _, backup := range latestByDay {
		keep[backup] = true
	}
	for _, backup := range latestByBucket {
		keep[backup] = true
	}

	for _, backup := range backups {
		if keep[backup] {
			continue
		}
		if err := os.Remove(backup); err != nil {
			log.Warn(err)
		}
	}
}

func calendarDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func DeleteBackups(file LedgerFile, store *config.Store) EditorFileResponse {
	path := store.JournalPath()
	dir := filepath.Dir(path)
	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil {
		return EditorFileResponse{Message: "Invalid file name"}
	}

	if !store.Get().Readonly {
		versions := utils.Glob(filePath, ".backup.*")
		for _, version := range versions {
			if err := os.Remove(version); err != nil {
				log.Warnf("Failed to remove backup %s: %v", version, err)
			}
		}
	}

	content, err := readLedgerFileWithVersions(dir, filePath)
	if err != nil {
		return EditorFileResponse{Message: "Failed to read file: " + err.Error()}
	}
	return EditorFileResponse{File: content}
}

func SaveFile(deps Deps, file LedgerFile) EditorSaveResponse {
	path := deps.Config.JournalPath()
	if extension := filepath.Ext(path); extension != "" && filepath.Ext(file.Name) != extension {
		return EditorSaveResponse{Errors: []FileError{}, Saved: false, Message: "File name must end with " + extension}
	}

	journalWriteMu.Lock()
	defer journalWriteMu.Unlock()

	errors, _, err := validateFile(file, deps.Config)
	if err != nil {
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "Validation failed"}
	}

	dir := filepath.Dir(path)

	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil {
		log.Warn(err)
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "Invalid file name"}
	}

	now := utils.Now()
	backupPath := filePath + ".backup." + now.Format("2006-01-02-15-04-05.000")

	err = os.MkdirAll(filepath.Dir(filePath), 0700)
	if err != nil {
		log.Warn(err)
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "Failed to create directory"}
	}

	fileStat, err := os.Stat(filePath)
	if err != nil && file.Operation != "overwrite" && file.Operation != "create" {
		log.Warn(err)
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "File does not exist"}
	}

	var perm os.FileMode = 0644
	backupCreated := false
	existed := err == nil
	if existed {
		if file.Operation == "create" {
			return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "File already exists"}
		}

		perm = fileStat.Mode().Perm()
		existingContent, err := os.ReadFile(filePath)
		if err != nil {
			log.Warn(err)
			return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "Failed to read file"}
		}

		err = os.WriteFile(backupPath, existingContent, perm)
		if err != nil {
			log.Warn(err)
			return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "Failed to create backup"}
		}
		backupCreated = true
	}

	if file.Operation == "create" {
		err = createLedgerFile(filePath, file.Content, perm)
		if os.IsExist(err) {
			return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "File already exists"}
		}
	} else {
		err = os.WriteFile(filePath, []byte(file.Content), perm)
	}
	if err != nil {
		log.Warn(err)
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: "Failed to write file"}
	}

	pruneOldBackups(filePath, now)

	syncResult := Sync(deps, SyncRequest{Journal: true})
	if success, ok := syncResult["success"].(bool); !ok || !success {
		// The journal on disk may now be unparsable (for example an include
		// outside this file broke). Put the previous content back rather than
		// reporting a successful save while every API keeps serving old data.
		if backupCreated {
			if oldContent, readErr := os.ReadFile(backupPath); readErr == nil {
				_ = os.WriteFile(filePath, oldContent, perm)
			}
		} else if !existed {
			_ = os.Remove(filePath)
		}
		message, _ := syncResult["message"].(string)
		if strings.TrimSpace(message) == "" {
			message = "The journal could not be synced after saving."
		}
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: false, Message: message}
	}

	content, readErr := readLedgerFileWithVersions(dir, filePath)
	if readErr != nil {
		return EditorSaveResponse{Errors: fileErrors(errors), Saved: true, Message: readErr.Error()}
	}
	return EditorSaveResponse{Errors: fileErrors(errors), Saved: true, File: content}
}

func createLedgerFile(path, content string, perm os.FileMode) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(content)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func ValidateFile(file LedgerFile, store *config.Store) EditorValidateResponse {
	errors, output, _ := validateFile(file, store)
	return EditorValidateResponse{Errors: fileErrors(errors), Output: output}
}

func validateFile(file LedgerFile, store *config.Store) ([]ledger.LedgerFileError, string, error) {
	path := store.JournalPath()
	if file.Name != "" {
		filePath, err := utils.BuildSubPath(filepath.Dir(path), file.Name)
		if err != nil || filePath == filepath.Clean(filepath.Dir(path)) {
			return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: "Invalid file name"}}, "", os.ErrInvalid
		}
		path = filePath
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: err.Error()}}, "", err
	}

	tmpfile, err := os.CreateTemp(filepath.Dir(path), "paisa-tmp-")
	if err != nil {
		return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: err.Error()}}, "", err
	}

	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(file.Content)); err != nil {
		return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: err.Error()}}, "", err
	}

	if err := tmpfile.Close(); err != nil {
		return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: err.Error()}}, "", err
	}

	return ledger.Cli().ValidateFile(tmpfile.Name())
}

func readLedgerFile(dir string, path string) (*LedgerFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, err
	}

	return &LedgerFile{
		Name:     filepath.ToSlash(name),
		Content:  string(content),
		Versions: []string{},
	}, nil
}

func readLedgerFileWithVersions(dir string, path string) (*LedgerFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	versions := utils.Glob(path, ".backup.*")
	versionPaths := make([]string, 0, len(versions))
	for _, version := range versions {
		name, err := filepath.Rel(dir, version)
		if err != nil {
			log.Warnf("Skipping backup path outside the journal directory: %s", version)
			continue
		}
		versionPaths = append(versionPaths, filepath.ToSlash(name))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(versionPaths)))

	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, err
	}

	return &LedgerFile{
		Name:     filepath.ToSlash(name),
		Content:  string(content),
		Versions: versionPaths,
	}, nil
}
