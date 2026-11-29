# Paisa Deep Review — offene Punkte (Stand 2026-11-29)

Basis: Deep-Review vom 2026-11-29, Release **0.8.7.1**. Alle als Fehler
klassifizierten Punkte aus dem Review sind umgesetzt; diese Datei hält nur die
bewusst zurückgestellten, überwiegend strukturellen Optimierungen und
Rest-Risiken fest. Jeder Punkt nennt Dateien, Ziel und Abnahmekriterien.

## 1. Tages-Timelines: Laufzeit und API-Payload

**Dateien**

- `internal/server/networth.go` (`computeNetworthTimeline`)
- `internal/server/allocation.go` (`computeAggregateTimeline`)
- `internal/server/liabilities/interest.go` (`computeOverviewTimeline`)
- `internal/server/monthly_review.go` (`computePositionValuations`)

**Problem**

Die Schleifen laufen Tag für Tag vom ersten Posting bis heute und summieren
dabei jeweils über alle Postings/Konten. Bei mehreren Jahren Historie wächst
sowohl die Laufzeit (`O(Tage × Postings)`) als auch die JSON-Antwort
(`/api/allocation` liefert einen Eintrag pro Tag und Konto). Das ist der
größte verbleibende Performance-Hebel.

**Vorschlag**

- Laufende Summen inkrementell fortschreiben statt pro Tag neu zu reduzieren.
- Timelines serverseitig auf Monatsende (oder bei Bedarf wöchentlich)
  downsamplen; letzter Punkt bleibt „heute“.
- API-Vertrag und Charts gemeinsam anpassen, damit keine Lücken entstehen.

**Abnahme**

- Kein `O(Tage × Postings)`-Reduzieren mehr pro Tag.
- Antwortgröße für 10 Jahre + 20 Konten deutlich reduziert.
- Networth-, Allocation- und Liabilities-Charts zeigen dieselben Endwerte wie
  vorher; Regressionstests decken Monats-/Tagesgrenzen ab.

## 2. Monthly Review: 14 Einzelabfragen mit `substr(date, 1, 10)`

**Dateien**

- `internal/server/monthly_review.go`
  (`computeMonthlyIncomeTrend`, `computeMonthlyComparisonTrend`)

**Problem**

Beide 7-Monats-Reihen laden jeweils eine eigene Abfrage, ingesamt 14 Scans pro
Request. `substr(date, 1, 10)` verhindert die Nutzung des `date`-Index.

**Vorschlag**

- Das gesamte Fenster (`selectedStart-6 Monate` bis `periodEnd`) einmal mit
  `date >= ? AND date < ?` laden.
- In Go nach Monat und (für den laufenden Monat) nach Stichtag filtern.
- Optional Ergebnis pro Monat/Request cachen.

**Abnahme**

- Eine Datenbankabfrage statt 14 für die Trends.
- Index wird verwendet (Query-Plan prüfen).
- `monthly_review_test.go` und die API-Goldens bleiben unverändert.

## 3. Backup-Export streamt nicht

**Datei**

- `internal/server/backup.go`

**Problem**

Das komplette ZIP wird in einem `bytes.Buffer` aufgebaut. Bei großen Journals
liegt der Rohinhalt plus Archiv gleichzeitig im Speicher.

**Vorschlag**

- `io.Pipe` + `zip.Writer` direkt in die HTTP-Response streamen.
- Fehler nach Response-Start als klaren Abbruch behandeln; `Content-Length`
  entfällt oder wird vorab berechnet.

**Abnahme**

- Backup eines großen Journals ohne 2× Archivgröße im RSS.
- ZIP bleibt vollständig lesbar; `backup_test.go` deckt weiterhin
  Redaction, DB-Ausschluss und Skipped-Manifest ab.

## 4. Preise: Delete+Reinsert statt Upsert

**Dateien**

- `internal/model/price/price.go`
- `internal/model/migrations/migrations.go`

**Problem**

Jeder Sync löscht die komplette Serie einer Commodity und schreibt sie neu.
Das erzeugt WAL-Wachstum, lange Schreib-Locks und macht parallele Writer
anfälliger für `SQLITE_BUSY`.

**Vorschlag**

- Unique Index `(commodity_type, commodity_id, date)`.
- `INSERT … ON CONFLICT DO UPDATE` verwenden; nur neue/geänderte Tage
  schreiben.
- Migration dedupliziert bestehende Zeilen vor dem Index.

**Abnahme**

- Wiederholter Sync schreibt nur neue/geänderte Zeilen.
- Keine doppelten `(type, id, date)`-Zeilen; Migrationstest mit bestehender DB.
- `UpsertMerged`- und Sync-Tests bleiben grün.

## 5. `model/cache.Lookup` ohne Unique-Index

**Datei**

- `internal/model/cache/cache.go`

**Problem**

Der verbleibende Code hat einen Mutex für die GC-Zeit, aber weiterhin keinen
Unique-Index auf `hash_key`. Bei parallelen Misses können Duplikate entstehen;
die Tabelle wächst bis zur 24-h-GC.

**Vorschlag**

- Unique Index auf `hash_key` und Upsert (`ON CONFLICT`) statt `db.Save`.
- Abgelaufene Zeilen beim Lesen ersetzen, nicht nur beim nächsten GC.
- Optional Größenlimit pro Lauf.

**Abnahme**

- Paralleler `Lookup` auf denselben Key erzeugt genau eine Zeile.
- `-race`-Test ohne Befund; XIRR-Cache bleibt funktional.

## 6. `GetFiles` liest alle Ledger-Dateien vollständig

**Datei**

- `internal/server/editor.go`

**Problem**

`GET /api/editor/files` liest jede gefundene Datei komplett in den Speicher,
nur um Dateinamen und Backup-Liste zu liefern. Bei großen Journal-Verzeichnissen
ist das unnötig teuer.

**Vorschlag**

- Metadaten (`Name`, `Versions`, Größe, mtime) liefern, `Content` leer lassen.
- Inhalt weiterhin über `POST /api/editor/file` laden.
- Frontend prüfen: nutzt die Dateiliste den Inhalt irgendwo?

**Abnahme**

- Dateiliste funktioniert ohne `Content`; Editor öffnet Dateien unverändert.
- Kein vollständiges Einlesen aller Dateien beim Listen-Endpunkt.

## 7. Frontend-Restpunkte

**Dateien**

- `src/lib/utils.ts` (`formatFloat`, `formatFloatUptoPrecision`,
  `formatPercentage`, `formatFixedWidthFloat`)
- `src/lib/spreadsheet.ts` (`deduplicateStatementTransactions`)
- `src/lib/cash_flow.ts`, `networth.ts`, `goals.ts`, `allocation.ts`
- `src/lib/utils.ts` (`reviveDates`)
- `src/lib/components/SearchQuery.svelte`

**Punkte**

1. `Intl.NumberFormat` ist nur in den wichtigsten Formatierern gecacht; die
   übrigen vier Funktionen bauen weiterhin pro Aufruf einen Formatter.
2. Die Statement-Deduplizierung ist `O(n²)` und parst pro Vergleich erneut
   Datum/Payee. Bucket nach `account|amount` und Datumsfenster.
3. Charts rendern nur beim Mount und reagieren nicht auf Resize/Scrollbar-
   Änderungen; `ResizeObserver` ergänzen.
4. `reviveDates` läuft weiterhin rekursiv über große Preis-Arrays.
5. Der Such-Editor zerstört seine `EditorView` nur beim Effect-Re-Run, nicht
   beim Unmount.

**Abnahme**

- Kein spürbarer Formatter-Overhead in Tabellen/Tooltips.
- 5k-Zeilen-Statement bleibt interaktiv.
- Charts bleiben nach Fenster-/Sidebar-Resize korrekt.
- Keine Listener-/Editor-Leaks beim Navigieren.

## 8. XIRR: Nicht-Konvergenz ist im API-Vertrag nicht sichtbar

**Dateien**

- `internal/xirr/xirr.go`
- `internal/service/xirr.go`
- `internal/server/*` (XIRR-Felder)
- `src/lib/api/*.ts`

**Problem**

Der Solver hat jetzt eine Bracket-Suche, gibt bei echtem Fehlschlag aber
weiterhin `0` zurück. Ein echtes 0-%-Ergebnis und „nicht berechenbar“ sind im
API/UI nicht unterscheidbar.

**Vorschlag**

- `XIRR` → `(decimal.Decimal, bool)` bzw. nullable API-Feld.
- Frontend zeigt „nicht verfügbar“ statt `0.00 %`.
- Alle abhängigen Strukturen und generierten Typen migrieren.

**Abnahme**

- Nicht konvergierende Cashflows liefern `null`/„n/a“.
- Echte 0-%-Fälle bleiben `0`.
- Goldens und Frontend-Typen aktualisiert.

## 9. Restliche stille Preis-Fallbacks

**Dateien**

- `internal/service/market.go`
- `internal/server/harvest.go`
- `internal/ledger/ledger.go`

**Problem**

`GetUnitPrice`/`GetPrice` fallen bei fehlendem Kurs weiterhin auf
`p.Amount`/`quantity` zurück; Harvest nutzt inzwischen `FindUnitPrice`, andere
Pfade nicht. Das ist als Notfallverhalten dokumentiert, kann aber Zahlen
verzerren.

**Vorschlag**

- Zentrale `PriceAvailable`-Prüfung plus Diagnose/Warnung pro Commodity
  (einmal pro Request, nicht pro Posting).
- Harvest/Tax/Networth verwenden konsistent `FindUnitPrice`.
- Optional Doctor-Regel „Asset ohne Preis“.

**Abnahme**

- Kein stiller 1:1-Fallback in Steuer-/Harvest-Pfaden.
- Diagnose zeigt fehlende Preise sichtbar.

## 10. Verbleibende kleine Restpunkte

- **Toasts**: i18n-Parameter werden in `bulma-toast` weiterhin als HTML
  eingesetzt. Entweder alle dynamischen Parameter escapen oder Toasts auf
  `textContent` umstellen; `{@html}`-Onboarding-Links brauchen dann einen
  separaten Raw-Helper.
- **`query.All`/`First`**: liefern bei DB-Fehler jetzt leer/`nil` statt den
  Prozess zu beenden. Das ist besser, aber ein späterer 500er mit Diagnose
  wäre ehrlicher als stille leere Ergebnisse.
- **`GetPrices`/Provider-Autocomplete**: einzelne Provider haben jetzt
  Timeouts/Limits; gemeinsamer Client und `context` pro Request wären
  konsistenter.
- **Preview/App-Duplikate**: `src/routes/preview/**` und `src/routes/(app)/**`
  sind teilweise auseinandergelaufen. Gemeinsame Komponenten extrahieren.
- **Monthly-Review-Vergleich bei kurzen Monaten**: bei heute Tag 29–31 wird der
  Februar voll (28 Tage) gegen den laufenden Monat verglichen; gewünschtes
  Verhalten fachlich festlegen und testen.

## Nicht mehr offen (in 0.8.7.1 erledigt)

- `log.Fatal`-Pfade, No-Account-API, Scraper-Timeouts, CII-Datenverlust,
  FIFO pro Commodity, deutscher Ausgabenkalender, Import-Datum/-Vorzeichen/
  Duplikate, Journal-Atomarität/-Locking, Sheet-Endungen, Backup-Regeln/
  Manifeste, Cache-Races, Harvest-Preis, Recent-Transactions-Limit,
  Retirement-Durchschnitt, Kreditkarten-Clamping, Frontend-Crashes und
  -Races, Modal-A11y, Monatslabels, Spinner-Zähler u. a.
