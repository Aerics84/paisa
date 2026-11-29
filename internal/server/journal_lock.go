package server

import "sync"

// journalWriteMu serializes read-validate-write sequences on the journal and
// sheet files. The importer's byte-offset rollback is only safe while no other
// request can rewrite the same file concurrently.
var journalWriteMu sync.Mutex
