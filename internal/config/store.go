package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"dario.cat/mergo"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

// ErrReadonly is returned by Store.Update when the loaded configuration is
// marked as read-only.
var ErrReadonly = errors.New("configuration is read-only")

// Store holds the active configuration behind a read/write lock. Published
// snapshots are never mutated in place: readers receive a deep clone and
// writers swap a freshly built snapshot atomically.
type Store struct {
	mu          sync.RWMutex
	config      Config
	configPath  string
	location    *time.Location
	initialized bool
	autoCreated bool
	onboarding  bool
	updateMu    sync.Mutex
}

// NewStore returns an empty, uninitialized store.
func NewStore() *Store {
	return &Store{}
}

// Clone returns a deep copy of the configuration. Callers may mutate the
// result without affecting the receiver.
func (c Config) Clone() Config {
	content, err := json.Marshal(c)
	if err != nil {
		panic(fmt.Sprintf("config.Clone: %v", err))
	}

	var clone Config
	if err := json.Unmarshal(content, &clone); err != nil {
		panic(fmt.Sprintf("config.Clone: %v", err))
	}

	return clone
}

// Load parses, validates and replaces the configuration. The previously
// published snapshot stays untouched when parsing or validation fails.
func (s *Store) Load(content []byte, path string) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	return s.loadLocked(content, path)
}

// loadLocked implements Load. The caller must hold updateMu.
func (s *Store) loadLocked(content []byte, path string) error {
	cfg, location, err := parseConfig(content)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.config = cfg
	s.location = location
	if path != "" {
		s.configPath = path
	}
	s.initialized = true

	return nil
}

// LoadFile reads the configuration file at path and loads it. The read and the
// swap happen under the same sequence lock so a concurrent Update or SaveConfig
// cannot be reverted by a stale read.
func (s *Store) LoadFile(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	content, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("failed to read config file %s: %w", absPath, err)
	}

	return s.loadLocked(content, absPath)
}

// Get returns a deep clone of the current configuration.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.config.Clone()
}

// Update applies mutate to a clone of the current configuration, validates
// the result, writes it to disk atomically and swaps the snapshot atomically.
// On any error the previous snapshot is kept.
//
// A successful login that upgrades a legacy password hash persists the whole
// configuration through this path, so paisa.yaml is rewritten without
// preserving comments.
func (s *Store) Update(mutate func(*Config) error) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	s.mu.RLock()
	current := s.config
	path := s.configPath
	s.mu.RUnlock()

	if current.Readonly {
		return ErrReadonly
	}

	if path == "" {
		return errors.New("configuration path is not set")
	}

	next := current.Clone()
	if err := mutate(&next); err != nil {
		return err
	}

	if err := validateConfig(next); err != nil {
		return err
	}

	location, err := loadLocation(next.TimeZone)
	if err != nil {
		return err
	}

	content, err := yaml.Marshal(next)
	if err != nil {
		return err
	}

	if err := writeFileAtomic(path, content, 0o644); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.config = next
	s.location = location

	return nil
}

// FinancialYearStartingMonth returns the configured first month of the
// financial year without cloning the whole configuration.
func (s *Store) FinancialYearStartingMonth() time.Month {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.config.FinancialYearStartingMonth
}

// HasUserAccounts reports whether at least one account is configured without
// cloning the whole configuration.
func (s *Store) HasUserAccounts() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.config.UserAccounts) > 0
}

// SalaryIncomeAccounts returns the configured salary account prefixes without
// cloning the whole configuration. Callers on hot posting loops use this
// instead of Store.Get().
func (s *Store) SalaryIncomeAccounts() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.config.SalaryIncomeAccounts == nil {
		return []string{"Income:Salary", "Income:Payroll"}
	}
	return append([]string(nil), (*s.config.SalaryIncomeAccounts)...)
}

// DefaultCurrency returns the configured default currency without cloning the
// whole configuration.
func (s *Store) DefaultCurrency() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.config.DefaultCurrency
}

// BudgetRollover reports whether unused budget carries over to the next month.
func (s *Store) BudgetRollover() BoolType {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.config.Budget.Rollover
}

// Path returns the absolute path of the loaded configuration file.
func (s *Store) Path() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.configPath
}

// ConfigDir returns the directory containing the configuration file.
func (s *Store) ConfigDir() string {
	return filepath.Dir(s.Path())
}

// JournalPath returns the path of the journal file. A relative journal path is
// resolved against the bound configuration directory; the result is only
// guaranteed to be absolute when the store was loaded from an absolute path.
func (s *Store) JournalPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !filepath.IsAbs(s.config.JournalPath) {
		return filepath.Join(filepath.Dir(s.configPath), s.config.JournalPath)
	}

	return s.config.JournalPath
}

// SheetDir returns the directory containing the sheet files, creating it when
// necessary.
func (s *Store) SheetDir() string {
	s.mu.RLock()
	dir := s.config.SheetsDirectory
	configDir := filepath.Dir(s.configPath)
	s.mu.RUnlock()

	if dir == "" {
		return filepath.Dir(s.JournalPath())
	}

	if !filepath.IsAbs(dir) {
		dir = filepath.Join(configDir, dir)
	}

	if err := os.MkdirAll(dir, 0750); err != nil {
		log.Errorf("Failed to create sheets directory %s: %v", dir, err)
	}

	return dir
}

// DBPath returns the path of the database file. A relative DB path is resolved
// against the bound configuration directory; the result is only guaranteed to
// be absolute when the store was loaded from an absolute path.
func (s *Store) DBPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !filepath.IsAbs(s.config.DBPath) {
		return filepath.Join(filepath.Dir(s.configPath), s.config.DBPath)
	}

	return s.config.DBPath
}

// TaxDeductionAccounts returns the configured tax deduction rules, falling
// back to the built-in defaults.
func (s *Store) TaxDeductionAccounts() []TaxDeductionAccount {
	rules := defaultTaxDeductionAccounts
	if cfg := s.Get(); cfg.TaxDeductions != nil && cfg.TaxDeductions.Accounts != nil {
		rules = *cfg.TaxDeductions.Accounts
	}
	return append([]TaxDeductionAccount(nil), rules...)
}

// SupportsTaxFeatures reports whether the configured tax regime has tax
// reports in the UI.
func (s *Store) SupportsTaxFeatures() bool {
	regime := s.Get().TaxRegime
	return regime == TaxRegimeIndia || regime == TaxRegimeGermany
}

// SupportsIndiaTaxFeatures reports whether the India tax reports apply.
func (s *Store) SupportsIndiaTaxFeatures() bool {
	return s.Get().TaxRegime == TaxRegimeIndia
}

// SupportsScheduleAL reports whether Schedule AL applies.
func (s *Store) SupportsScheduleAL() bool {
	return s.Get().TaxRegime == TaxRegimeIndia
}

// SupportsGermanyTaxFeatures reports whether the Germany tax reports apply.
func (s *Store) SupportsGermanyTaxFeatures() bool {
	return s.Get().TaxRegime == TaxRegimeGermany
}

// Save validates content, installs it as the current snapshot and writes it to
// the bound path.
func (s *Store) Save(content []byte) error {
	return s.saveContent(content)
}

// TimeZone returns the configured time zone, falling back to time.Local.
func (s *Store) TimeZone() *time.Location {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.location != nil {
		return s.location
	}

	return time.Local
}

// MarkAutoCreated records that a minimal configuration was generated by this
// process and is still awaiting onboarding.
func (s *Store) MarkAutoCreated() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.autoCreated = true
	s.initialized = false
}

// AutoCreated reports whether the current configuration was generated by this
// process and has not been initialized by the user yet.
func (s *Store) AutoCreated() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.autoCreated
}

// Initialized reports whether a configuration has been loaded from disk.
func (s *Store) Initialized() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.initialized
}

// TryBeginOnboarding atomically claims the onboarding lock. It succeeds at
// most once while the configuration is auto-created and not yet initialized.
func (s *Store) TryBeginOnboarding() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.autoCreated || s.initialized || s.onboarding {
		return false
	}

	s.onboarding = true
	return true
}

// AbortOnboarding releases the onboarding lock after a failed attempt so the
// user can retry. An auto-created configuration that had been loaded by the
// failed attempt is marked uninitialized again, otherwise the retry would look
// like an already-configured installation.
func (s *Store) AbortOnboarding() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.autoCreated {
		s.initialized = false
	}
	s.onboarding = false
}

// MarkInitialized marks onboarding as complete and retires auto-created state.
func (s *Store) MarkInitialized() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.initialized = true
	s.autoCreated = false
	s.onboarding = false
}

// saveContent validates content and writes it to the bound path before
// publishing it as the current snapshot. A validation or write failure leaves
// both the in-memory snapshot and the file untouched, so a crash or a failed
// write can never leave memory and disk disagreeing.
func (s *Store) saveContent(content []byte) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	cfg, location, err := parseConfig(content)
	if err != nil {
		return err
	}

	s.mu.RLock()
	path := s.configPath
	s.mu.RUnlock()

	if path == "" {
		return errors.New("configuration path is not set")
	}

	// The store has always persisted the normalized snapshot rather than the
	// raw request bytes, which drops comments; keep that behavior.
	persisted, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	if err := writeFileAtomic(path, persisted, 0o644); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.config = cfg
	s.location = location
	s.initialized = true

	return nil
}

// writeSnapshotLocked writes the current snapshot to the configured path. The
// caller must hold updateMu.
func (s *Store) writeSnapshotLocked() error {
	s.mu.RLock()
	cfg := s.config
	path := s.configPath
	s.mu.RUnlock()

	if path == "" {
		return errors.New("configuration path is not set")
	}

	content, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return writeFileAtomic(path, content, 0o644)
}

// writeFileAtomic writes content to a temporary file next to path and renames
// it into place. The rename replaces the target atomically on supported
// filesystems, so readers see either the old or the new file, never a partial
// one. An existing file's permission bits are preserved.
func writeFileAtomic(path string, content []byte, defaultMode os.FileMode) error {
	dir := filepath.Dir(path)
	mode := defaultMode

	info, err := os.Stat(path)
	switch {
	case err == nil:
		mode = info.Mode().Perm()
	case !os.IsNotExist(err):
		return err
	}

	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("failed to create temporary config file: %w", err)
	}
	tempPath := temp.Name()

	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}

	if err := temp.Chmod(mode); err != nil {
		cleanup()
		return fmt.Errorf("failed to set config file permissions: %w", err)
	}

	if _, err := temp.Write(content); err != nil {
		cleanup()
		return fmt.Errorf("failed to write temporary config file: %w", err)
	}

	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("failed to sync temporary config file: %w", err)
	}

	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("failed to close temporary config file: %w", err)
	}

	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("failed to replace config file: %w", err)
	}

	return nil
}

// parseConfig turns raw YAML into a validated, defaulted configuration.
func parseConfig(content []byte) (Config, *time.Location, error) {
	var configJson any
	if err := yaml.Unmarshal(content, &configJson); err != nil {
		return Config{}, nil, err
	}

	normalizeConfig(configJson)

	rawConfig := map[string]any{}
	if err := yaml.Unmarshal(content, &rawConfig); err != nil {
		return Config{}, nil, err
	}

	if err := schema.Validate(configJson); err != nil {
		return Config{}, nil, errors.New(fmt.Sprintf("Invalid configuration\n%#v", err))
	}

	cfg := Config{}
	if err := yaml.Unmarshal(content, &cfg); err != nil {
		return Config{}, nil, err
	}

	for i := range cfg.Commodities {
		cfg.Commodities[i].Price.Provider = normalizePriceProvider(cfg.Commodities[i].Price.Provider)
	}

	if err := mergo.Merge(&cfg, defaultConfig, mergo.WithOverrideEmptySlice); err != nil {
		return Config{}, nil, err
	}

	applyRegionalProfileDefaults(rawConfig, &cfg)

	location, err := loadLocation(cfg.TimeZone)
	if err != nil {
		return Config{}, nil, err
	}

	return cfg, location, nil
}

// validateConfig validates a fully built configuration by round-tripping it
// through JSON, which the schema compiler expects as a generic object.
func validateConfig(cfg Config) error {
	content, err := json.Marshal(cfg)
	if err != nil {
		return err
	}

	object := map[string]any{}
	if err := json.Unmarshal(content, &object); err != nil {
		return err
	}

	// Optional struct fields without a JSON omitempty tag serialize as null;
	// the schema treats a missing key as unset, not null.
	for key, value := range object {
		if value == nil {
			delete(object, key)
		}
	}

	if err := schema.Validate(object); err != nil {
		return errors.New(fmt.Sprintf("Invalid configuration\n%#v", err))
	}

	return nil
}

func loadLocation(timeZone string) (*time.Location, error) {
	if timeZone == "" {
		return time.Local, nil
	}

	location, err := time.LoadLocation(timeZone)
	if err != nil {
		return nil, errors.New(fmt.Sprintf("Invalid time zone: %s\n%#v", timeZone, err))
	}

	return location, nil
}
