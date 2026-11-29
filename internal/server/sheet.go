package server

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"os"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/bmatcuk/doublestar/v4"
	log "github.com/sirupsen/logrus"
)

const EXTENSION = ".paisa"

type SheetFile struct {
	Name      string   `json:"name"`
	Content   string   `json:"content"`
	Versions  []string `json:"versions"`
	Operation string   `json:"operation"`
}

func GetSheets(deps Deps) SheetFilesResponse {
	db := deps.DB
	dir := deps.Config.SheetDir()
	paths, _ := doublestar.FilepathGlob(dir + "/**/*" + EXTENSION)

	files := []SheetFile{}
	for _, path := range paths {
		file, err := readSheetFileWithVersions(dir, path)
		if err != nil {
			log.Warnf("Skipping unreadable sheet file %s: %v", path, err)
			continue
		}
		files = append(files, *file)
	}

	postings := query.Init(db).All()
	postings = service.PopulateMarketPrice(db, postings)

	return SheetFilesResponse{Files: files, Postings: nonNilSlice(postings)}
}

func validateSheetFileName(name string) error {
	if !strings.EqualFold(filepath.Ext(name), EXTENSION) {
		return fmt.Errorf("sheet file name must end with %s", EXTENSION)
	}
	return nil
}

func GetSheet(file SheetFile, store *config.Store) SheetFileResponse {
	if err := validateSheetFileName(file.Name); err != nil {
		return SheetFileResponse{Message: err.Error()}
	}
	dir := store.SheetDir()
	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil {
		return SheetFileResponse{Message: "Invalid file name"}
	}
	content, err := readSheetFile(dir, filePath)
	if err != nil {
		return SheetFileResponse{Message: "Failed to read file: " + err.Error()}
	}
	return SheetFileResponse{File: content}
}

func DeleteSheetBackups(file SheetFile, store *config.Store) SheetFileResponse {
	if err := validateSheetFileName(file.Name); err != nil {
		return SheetFileResponse{Message: err.Error()}
	}
	dir := store.SheetDir()
	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil {
		return SheetFileResponse{Message: "Invalid file name"}
	}

	if !store.Get().Readonly {
		versions := utils.Glob(filePath, ".backup.*")
		for _, version := range versions {
			if err := os.Remove(version); err != nil {
				log.Warnf("Failed to remove sheet backup %s: %v", version, err)
			}
		}
	}

	content, err := readSheetFileWithVersions(dir, filePath)
	if err != nil {
		return SheetFileResponse{Message: "Failed to read file: " + err.Error()}
	}
	return SheetFileResponse{File: content}
}

func SaveSheetFile(deps Deps, file SheetFile) SheetSaveResponse {
	if err := validateSheetFileName(file.Name); err != nil {
		return SheetSaveResponse{Saved: false, Message: err.Error()}
	}
	dir := deps.Config.SheetDir()

	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil {
		log.Warn(err)
		return SheetSaveResponse{Saved: false, Message: "Invalid file name"}
	}

	now := utils.Now()
	backupPath := filePath + ".backup." + now.Format("2006-01-02-15-04-05.000")

	err = os.MkdirAll(filepath.Dir(filePath), 0700)
	if err != nil {
		log.Warn(err)
		return SheetSaveResponse{Saved: false, Message: "Failed to create directory"}
	}

	fileStat, err := os.Stat(filePath)
	if err != nil && file.Operation != "overwrite" && file.Operation != "create" {
		log.Warn(err)
		return SheetSaveResponse{Saved: false, Message: "File does not exist"}
	}

	var perm os.FileMode = 0644
	if err == nil {
		if file.Operation == "create" {
			return SheetSaveResponse{Saved: false, Message: "File already exists"}
		}

		perm = fileStat.Mode().Perm()
		existingContent, err := os.ReadFile(filePath)
		if err != nil {
			log.Warn(err)
			return SheetSaveResponse{Saved: false, Message: "Failed to read file"}
		}

		err = os.WriteFile(backupPath, existingContent, perm)
		if err != nil {
			log.Warn(err)
			return SheetSaveResponse{Saved: false, Message: "Failed to create backup"}
		}
	}

	err = os.WriteFile(filePath, []byte(file.Content), perm)
	if err != nil {
		log.Warn(err)
		return SheetSaveResponse{Saved: false, Message: "Failed to write file"}
	}

	pruneOldBackups(filePath, now)

	content, readErr := readSheetFileWithVersions(dir, filePath)
	if readErr != nil {
		return SheetSaveResponse{Saved: true, Message: readErr.Error()}
	}
	return SheetSaveResponse{Saved: true, File: content}
}

func readSheetFile(dir string, path string) (*SheetFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, err
	}

	return &SheetFile{
		Name:     name,
		Content:  string(content),
		Versions: []string{},
	}, nil
}

func readSheetFileWithVersions(dir string, path string) (*SheetFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	versions := utils.Glob(path, ".backup.*")
	versionPaths := make([]string, 0, len(versions))
	for _, version := range versions {
		name, err := filepath.Rel(dir, version)
		if err != nil {
			log.Warnf("Skipping sheet backup outside the sheet directory: %s", version)
			continue
		}
		versionPaths = append(versionPaths, name)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(versionPaths)))

	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, err
	}

	return &SheetFile{
		Name:     name,
		Content:  string(content),
		Versions: versionPaths,
	}, nil
}
