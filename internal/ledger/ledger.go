package ledger

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"strconv"
	"time"

	"github.com/gofrs/uuid"
	"github.com/google/btree"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"

	"encoding/json"

	"github.com/ananthakumaran/paisa/internal/binary"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/utils"
)

type LedgerFileError struct {
	FileName string `json:"file_name,omitempty"`
	LineFrom uint64 `json:"line_from"`
	LineTo   uint64 `json:"line_to"`
	Error    string `json:"error"`
	Message  string `json:"message"`
}

func (e LedgerFileError) String() string {
	if e.FileName == "" {
		return e.Message
	}
	location := fmt.Sprintf("%s:%d", e.FileName, e.LineFrom)
	if e.LineTo > e.LineFrom {
		location += fmt.Sprintf("-%d", e.LineTo)
	}
	return location + "\n" + e.Message
}

type Ledger interface {
	ValidateFile(journalPath string) ([]LedgerFileError, string, error)
	Parse(journalPath string, prices []price.Price) ([]*posting.Posting, error)
	Prices(jornalPath string) ([]price.Price, error)
	Files(journalPath string) ([]string, error)
}

type LedgerCLI struct{}
type HLedgerCLI struct{}
type Beancount struct{}

func Cli() Ledger {
	if config.GetConfig().LedgerCli == "hledger" {
		return HLedgerCLI{}
	}

	if config.GetConfig().LedgerCli == "beancount" {
		return Beancount{}
	}

	return LedgerCLI{}
}

func (LedgerCLI) ValidateFile(journalPath string) ([]LedgerFileError, string, error) {
	errors := []LedgerFileError{}

	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return errors, "", err
	}

	var output, error bytes.Buffer
	args := []string{"--args-only"}
	if config.GetConfig().Strict == config.Yes {
		args = append(args, "--pedantic")
	}
	args = append(args, "-f", journalPath, "balance")
	err = utils.Exec(ledgerPath, &output, &error, args...)
	if err == nil {
		return errors, utils.Dos2Unix(output.String()), nil
	}

	return parseLedgerErrors(utils.Dos2Unix(error.String()), journalPath), "", err
}

func parseLedgerErrors(output string, journalPath string) []LedgerFileError {
	errors := []LedgerFileError{}
	journalDir, dirErr := filepath.Abs(filepath.Dir(journalPath))
	re := regexp.MustCompile(`(?m)While parsing file "([^"]+)", line ([0-9]+):\s*\n(?:(?:While|>).*\n)*((?:.*\n)*?Error: .*\n)`)
	transactionRE := regexp.MustCompile(`While balancing transaction from "([^"]+)", lines ([0-9]+)-([0-9]+):`)

	for _, match := range re.FindAllStringSubmatch(output, -1) {
		fileName := match[1]
		lineFrom, _ := strconv.ParseUint(match[2], 10, 64)
		lineTo := lineFrom
		if transaction := transactionRE.FindStringSubmatch(match[0]); transaction != nil {
			fileName = transaction[1]
			lineFrom, _ = strconv.ParseUint(transaction[2], 10, 64)
			lineTo, _ = strconv.ParseUint(transaction[3], 10, 64)
		}
		if dirErr == nil && filepath.IsAbs(fileName) {
			if relativePath, err := filepath.Rel(journalDir, fileName); err == nil {
				fileName = relativePath
			}
		}
		errors = append(errors, LedgerFileError{FileName: fileName, LineFrom: lineFrom, LineTo: lineTo, Message: match[3]})
	}
	return errors
}

func (LedgerCLI) Parse(journalPath string, _prices []price.Price) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	postings, err := execLedgerCommand(journalPath, []string{})

	if err != nil {
		return nil, err
	}

	budgetPostings, err := execLedgerCommand(journalPath, []string{"--now", strconv.Itoa(utils.Now().Year() + 3), "--budget"})
	budgetPostings = lo.Filter(budgetPostings, func(p *posting.Posting, _ int) bool {
		return p.Payee == "Budget transaction"
	})

	if err != nil {
		return nil, err
	}

	return append(postings, budgetPostings...), nil
}

func (LedgerCLI) Prices(journalPath string) ([]price.Price, error) {
	var prices []price.Price

	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return prices, err
	}

	var output, error bytes.Buffer
	err = utils.Exec(ledgerPath, &output, &error, "--args-only", "-f", journalPath, "pricesdb", "--pricedb-format", "P %(datetime) %(display_account) %(quantity(scrub(display_amount))) %(commodity(scrub(display_amount)))\n")
	if err != nil {
		log.Error(error.String())
		return prices, err
	}

	return parseLedgerPrices(utils.Dos2Unix(output.String()), config.DefaultCurrency())
}

func (LedgerCLI) Files(journalPath string) ([]string, error) {
	return journalFiles(journalPath), nil
}

func (HLedgerCLI) ValidateFile(journalPath string) ([]LedgerFileError, string, error) {
	errors := []LedgerFileError{}
	path, err := binary.LookPath("hledger")
	if err != nil {
		return errors, "", err
	}

	var output, error bytes.Buffer
	args := []string{"-f", journalPath, "--auto"}
	if config.GetConfig().Strict == config.Yes {
		args = append(args, "--strict")
	}
	args = append(args, "balance")
	err = utils.Exec(path, &output, &error, args...)
	if err == nil {
		return errors, utils.Dos2Unix(output.String()), nil
	}

	// Greedy path capture so drive letters ("C:\...") and other colons in the
	// file name are not mistaken for the line-number separator.
	re := regexp.MustCompile(`(?m)^hledger: Error: (.+):([0-9]+)(?:-([0-9]+))?:?[ \t]*\r?\n((?:.*\r?\n)*)`)
	matches := re.FindAllStringSubmatch(utils.Dos2Unix(error.String()), -1)
	journalDir := filepath.Dir(journalPath)

	for _, match := range matches {
		fileName := match[1]
		if relative, err := filepath.Rel(journalDir, fileName); err == nil {
			fileName = relative
		}
		lineFrom, _ := strconv.ParseUint(match[2], 10, 64)
		lineTo := lineFrom
		if match[3] != "" {
			lineTo, _ = strconv.ParseUint(match[3], 10, 64)
		}

		errors = append(errors, LedgerFileError{
			FileName: fileName,
			LineFrom: lineFrom,
			LineTo:   lineTo,
			Message:  strings.TrimSpace(match[4]),
		})
	}

	return errors, "", err
}

func (HLedgerCLI) Parse(journalPath string, prices []price.Price) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	postings, err := execHLedgerCommand(journalPath, prices, []string{})
	if err != nil {
		return nil, err
	}

	timeRange := fmt.Sprintf("%d..%d", utils.Now().Year()-3, utils.Now().Year()+3)
	budgetPostings, err := execHLedgerCommand(journalPath, prices, []string{"--ignore-assertions", "--forecast=" + timeRange, "tag:_generated-transaction"})

	if err != nil {
		return nil, err
	}

	return append(postings, budgetPostings...), nil

}

func (HLedgerCLI) Prices(journalPath string) ([]price.Price, error) {
	var prices []price.Price

	path, err := binary.LookPath("hledger")
	if err != nil {
		log.Error(err)
		return prices, err
	}

	commodities, err := parseHLedgerCommodities(journalPath)
	if err != nil {
		log.Error(err)
		return prices, err
	}

	commoditiesStyles := lo.Map(commodities, func(c string, _ int) string {
		return fmt.Sprintf(`--commodity-style="%s" 1,000.00`, c)
	})

	args := append([]string{"-f", journalPath, "--infer-market-prices", "--infer-costs", "prices"}, commoditiesStyles...)

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, args...)
	if err != nil {
		log.Error(error.String())
		return prices, err
	}

	return parseHLedgerPrices(utils.Dos2Unix(output.String()), config.DefaultCurrency())
}

func (HLedgerCLI) Files(journalPath string) ([]string, error) {
	return journalFiles(journalPath), nil
}

func runBeanQuery(journalPath, format, query string) ([]byte, error) {
	path, err := binary.LookPath("bean-query")
	if err != nil {
		return nil, fmt.Errorf("bean-query is required (install beanquery for Beancount 3): %w", err)
	}

	var output, stderr bytes.Buffer
	if err := utils.Exec(path, &output, &stderr, "-f", format, journalPath, query); err != nil {
		return nil, fmt.Errorf("bean-query: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return output.Bytes(), nil
}

func beanQueryVersion() (string, error) {
	path, err := binary.LookPath("bean-query")
	if err != nil {
		return "", fmt.Errorf("bean-query is required (install beanquery for Beancount 3): %w", err)
	}

	var output, stderr bytes.Buffer
	if err := utils.Exec(path, &output, &stderr, "--version"); err != nil {
		return "", fmt.Errorf("bean-query --version: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(output.String()), nil
}

func (Beancount) ValidateFile(journalPath string) ([]LedgerFileError, string, error) {
	errors := []LedgerFileError{}

	path, err := binary.LookPath("bean-check")
	if err != nil {
		return errors, "", err
	}

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, journalPath)
	if err == nil {
		preview, err := runBeanQuery(journalPath, "text", "SELECT account, str(sum(position)) AS balance GROUP BY account ORDER BY account")
		if err != nil {
			log.Error(err)
			return nil, "", err
		}
		return errors, utils.Dos2Unix(string(preview)), nil
	}

	return parseBeancountErrors(error.String()), "", err
}

func parseBeancountErrors(stderr string) []LedgerFileError {
	errors := []LedgerFileError{}
	re := regexp.MustCompile(`(?:.*):([0-9]+):\s+(.+)`)

	for line := range strings.SplitSeq(utils.Dos2Unix(stderr), "\n") {
		match := re.FindStringSubmatch(line)
		if len(match) == 0 {
			if strings.TrimSpace(line) == "" {
				continue
			}
			if len(errors) == 0 {
				errors = append(errors, LedgerFileError{Message: line})
				continue
			}
			lastError := errors[len(errors)-1]
			lastError.Message = lastError.Message + "\n" + line
			errors[len(errors)-1] = lastError
		} else {
			lineno, _ := strconv.ParseUint(match[1], 10, 64)
			errors = append(errors, LedgerFileError{LineFrom: lineno, LineTo: lineno, Message: match[2]})
		}
	}
	return errors
}

func parseBeancountNumber(value string) (decimal.Decimal, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "Decimal('")
	value = strings.TrimSuffix(value, "')")
	return decimal.NewFromString(value)
}

func beancountRecordLineNumber(record []string, statusIndex, lineIndex int) (uint64, bool, error) {
	if strings.TrimSpace(record[statusIndex]) == "P" {
		return 0, false, nil
	}

	lineNumber, err := strconv.ParseUint(strings.TrimSpace(record[lineIndex]), 10, 64)
	if err != nil {
		return 0, false, err
	}
	return lineNumber, true, nil
}

func (Beancount) Parse(journalPath string, prices []price.Price) ([]*posting.Posting, error) {
	pricesTree := buildPricesTree(prices)

	type Range struct {
		Begin uint64
		End   uint64
	}

	transactionRanges := make(map[string]Range)

	var postings []*posting.Posting
	const (
		Date = iota
		Payee
		Narration
		Account
		Commodity
		Quantity
		Amount
		CostCurrency
		FileName
		LineNumber
		TransactionID
		Status
		TagRecurring
		TagPeriod
		TaxCategory
	)
	// Stringify decimals to bypass bean-query's precision-losing numeric CSV renderer.
	// Look up source metadata directly: standalone beanquery's filename and
	// location columns can fail on generated postings from Beancount 2.
	output, err := runBeanQuery(journalPath, "csv", "select date,payee,narration,account,currency,str(number(units(position))),str(number(cost(position))),currency(cost(position)),ANY_META('filename'),ANY_META('lineno'),id,flag,ANY_META('recurring'),ANY_META('period'),META('tax_category')")
	if err != nil {
		return nil, err
	}

	reader := csv.NewReader(bytes.NewReader(output))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	dir := filepath.Dir(config.GetJournalPath())

	for _, record := range records[1:] {
		date, err := time.ParseInLocation("2006-01-02", record[Date], config.TimeZone())
		if err != nil {
			return nil, err
		}

		quantity, err := parseBeancountNumber(record[Quantity])
		if err != nil {
			return nil, err
		}

		amountText := strings.TrimSpace(record[Amount])
		costCurrency := utils.UnQuote(strings.TrimSpace(record[CostCurrency]))
		amount := quantity
		if amountText != "" {
			amount, err = parseBeancountNumber(amountText)
			if err != nil {
				return nil, err
			}
		} else {
			costCurrency = utils.UnQuote(strings.TrimSpace(record[Commodity]))
		}

		if costCurrency != config.DefaultCurrency() {
			pr := lookupPrice(pricesTree, costCurrency, date)
			if !pr.Equal(decimal.Zero) {
				amount = amount.Mul(pr)
			} else {
				// Storing the foreign amount as if it were the default currency
				// silently corrupts cost basis and gains. Keep it visible in the
				// log instead of failing the whole journal.
				log.Warnf("No %s/%s rate on %s for %s %s; value may be misstated",
					costCurrency, config.DefaultCurrency(), date.Format("2006-01-02"), record[Account], record[Commodity])
			}
		}

		fileName, err := filepath.Rel(dir, record[FileName])

		payee := strings.TrimSpace(record[Payee])
		narration := strings.TrimSpace(record[Narration])
		if narration != "" {
			if payee != "" {
				payee += " | "
			}
			payee += narration
		}

		var status string
		if record[Status] == "*" {
			status = "cleared"
		} else if record[Status] == "!" {
			status = "pending"
		} else {
			status = "unmarked"
		}

		lineNumber, editable, err := beancountRecordLineNumber(record, Status, LineNumber)
		if err != nil {
			return nil, err
		}

		// Padding is generated from directives, not a transaction that can be edited.
		// Older bean-query versions report line 0; newer ones report the balance line.
		if editable {
			r := transactionRanges[record[TransactionID]]
			if r.Begin == 0 || r.Begin > lineNumber {
				r.Begin = lineNumber
			}

			if r.End == 0 || r.End < lineNumber {
				r.End = lineNumber
			}
			transactionRanges[record[TransactionID]] = r
		}

		posting := posting.Posting{
			Date:          date,
			Payee:         payee,
			Account:       strings.TrimSpace(record[Account]),
			Commodity:     utils.UnQuote(strings.TrimSpace(record[Commodity])),
			Quantity:      quantity,
			Amount:        amount,
			TransactionID: record[TransactionID],
			Status:        status,
			TagRecurring:  strings.TrimSpace(record[TagRecurring]),
			TagPeriod:     strings.TrimSpace(record[TagPeriod]),
			TaxCategory:   utils.UnQuote(strings.TrimSpace(record[TaxCategory])),
			Forecast:      false,
			FileName:      fileName}
		postings = append(postings, &posting)

	}

	postings = lo.Map(postings, func(p *posting.Posting, _ int) *posting.Posting {
		r := transactionRanges[p.TransactionID]
		p.TransactionBeginLine = max(r.Begin, 1) - 1
		p.TransactionEndLine = r.End + 1
		return p
	})

	return postings, nil
}

func beancountPriceTable(version string) string {
	if strings.Contains(strings.ToLower(strings.TrimSpace(version)), "beancount 2.") {
		return "prices"
	}
	return "#prices"
}

func (Beancount) Prices(journalPath string) ([]price.Price, error) {
	version, err := beanQueryVersion()
	if err != nil {
		return nil, err
	}

	table := beancountPriceTable(version)
	query := fmt.Sprintf("SELECT date, currency, amount.number, amount.currency FROM %s", table)
	if table == "#prices" {
		query = "SELECT date, currency, str(number(amount)), currency(amount) FROM #prices ORDER BY date, currency"
	}

	output, err := runBeanQuery(journalPath, "csv", query)
	if err != nil {
		return nil, err
	}

	if table == "prices" {
		return parseBeancountPrices(utils.Dos2Unix(string(output)), config.DefaultCurrency())
	}
	return parseBeanQueryPrices(output, config.DefaultCurrency())
}

func parseHLedgerCommodities(journalPath string) ([]string, error) {
	var commodities []string

	path, err := binary.LookPath("hledger")
	if err != nil {
		return commodities, err
	}

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, "-f", journalPath, "commodities")
	if err != nil {
		log.Error(error.String())
		return commodities, err
	}

	lines := strings.SplitSeq(utils.Dos2Unix(output.String()), "\n")

	for line := range lines {
		commodity := utils.UnQuote(strings.TrimSpace(line))
		if commodity != "" {
			commodities = append(commodities, commodity)
		}
	}

	return commodities, nil
}

// A quote starts a quoted commodity, never a bare one.
const priceCommodityPattern = `("[^"\r\n]+"|[^\s\d."-]+)`

func parseLedgerPrices(output string, defaultCurrency string) ([]price.Price, error) {
	var prices []price.Price
	re := regexp.MustCompile(`P (\d{4}/\d{2}/\d{2}) (?:\d{2}:\d{2}:\d{2}) ` + priceCommodityPattern + ` ([^\n]+)\n`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		target, value, err := parseAmount(match[3])
		if err != nil {
			return nil, err
		}

		commodity := utils.UnQuote(match[2])
		if target != defaultCurrency {
			// Accept the inverse direction (default currency priced in a foreign
			// commodity) just like the hledger parser does.
			if commodity != defaultCurrency || value.IsZero() {
				continue
			}
			commodity = target
			value = decimal.NewFromInt(1).Div(value)
		}

		date, err := time.ParseInLocation("2006/01/02", match[1], config.TimeZone())
		if err != nil {
			return nil, err
		}

		prices = append(prices, price.Price{Date: date, CommodityName: commodity, CommodityID: commodity, CommodityType: config.Unknown, Value: value})

	}
	return prices, nil
}

func parseHLedgerPrices(output string, defaultCurrency string) ([]price.Price, error) {
	var prices []price.Price
	re := regexp.MustCompile(`P (\d{4}-\d{2}-\d{2}) ` + priceCommodityPattern + ` ([^\n]+)\n`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		amount := strings.TrimSpace(match[3])
		// hledger emits synthetic cost-basis prices for sales as lot amounts,
		// e.g. `P 2021-11-05 EUR 0.003 "US..." {305,04 EUR}`. They describe a
		// lot rather than a market price and must not abort the sync.
		if strings.ContainsAny(amount, "{[") {
			log.Debugf("Skipping hledger lot price: %s", amount)
			continue
		}
		target, value, err := parseAmount(amount)
		if err != nil {
			return nil, err
		}

		commodity := utils.UnQuote(match[2])
		if target != defaultCurrency {
			if commodity == defaultCurrency && !value.Equal(decimal.Zero) {
				commodity = target
				target = defaultCurrency
				value = decimal.NewFromInt(1).Div(value)
			} else {
				continue
			}
		}

		date, err := time.ParseInLocation("2006-01-02", match[1], config.TimeZone())
		if err != nil {
			return nil, err
		}

		prices = append(prices, price.Price{Date: date, CommodityName: commodity, CommodityID: commodity, CommodityType: config.Unknown, Value: value})

	}
	return prices, nil
}

func parseBeancountPrices(output string, defaultCurrency string) ([]price.Price, error) {
	var prices []price.Price
	records, err := csv.NewReader(strings.NewReader(output)).ReadAll()
	if err != nil {
		return nil, err
	}

	if len(records) == 0 {
		return prices, nil
	}

	for _, record := range records[1:] {
		if len(record) < 4 {
			return nil, fmt.Errorf("unexpected beancount price row: %v", record)
		}

		value, err := decimal.NewFromString(strings.TrimSpace(record[2]))
		if err != nil {
			return nil, err
		}
		p, err := beancountPrice(record[0], utils.UnQuote(strings.TrimSpace(record[1])), utils.UnQuote(strings.TrimSpace(record[3])), value, defaultCurrency)
		if err != nil {
			return nil, err
		}
		if p != nil {
			prices = append(prices, *p)
		}
	}
	return prices, nil
}

func parseBeanQueryPrices(data []byte, defaultCurrency string) ([]price.Price, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 4
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("bean-query returned no price CSV header")
	}

	var prices []price.Price
	for _, record := range records[1:] {
		value, err := parseBeancountNumber(record[2])
		if err != nil {
			return nil, err
		}
		p, err := beancountPrice(record[0], utils.UnQuote(strings.TrimSpace(record[1])), utils.UnQuote(strings.TrimSpace(record[3])), value, defaultCurrency)
		if err != nil {
			return nil, err
		}
		if p != nil {
			prices = append(prices, *p)
		}
	}
	return prices, nil
}

func beancountPrice(dateString, commodity, target string, value decimal.Decimal, defaultCurrency string) (*price.Price, error) {
	if target != defaultCurrency {
		if commodity != defaultCurrency || value.IsZero() {
			return nil, nil
		}
		commodity = target
		value = decimal.NewFromInt(1).Div(value)
	}

	date, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateString), config.TimeZone())
	if err != nil {
		return nil, err
	}
	return &price.Price{Date: date, CommodityName: commodity, CommodityID: commodity, CommodityType: config.Unknown, Value: value}, nil
}

func (Beancount) Files(journalPath string) ([]string, error) {
	visited := make(map[string]bool)
	files := parseBeancountIncludes(journalPath, visited)

	path, err := binary.LookPath("bean-query")
	if err == nil {
		var output, error bytes.Buffer
		err = utils.Exec(path, &output, &error, "-f", "csv", journalPath, "select distinct filename")
		if err == nil {
			reader := csv.NewReader(bytes.NewBuffer(output.Bytes()))
			records, err := reader.ReadAll()
			if err == nil && len(records) > 1 {
				for _, record := range records[1:] {
					if len(record) == 0 {
						continue
					}
					fileName := strings.TrimSpace(record[0])
					if fileName == "" {
						continue
					}
					abs, err := filepath.Abs(fileName)
					if err != nil {
						abs = fileName
					}
					abs = filepath.Clean(abs)
					if !visited[abs] {
						visited[abs] = true
						files = append(files, abs)
					}
				}
			}
		}
	}

	if len(files) == 0 {
		return []string{journalPath}, nil
	}

	return files, nil
}

func parseBeancountIncludes(journalPath string, visited map[string]bool) []string {
	absPath, err := filepath.Abs(journalPath)
	if err != nil {
		absPath = journalPath
	}
	absPath = filepath.Clean(absPath)
	if visited[absPath] {
		return nil
	}
	visited[absPath] = true

	var files []string
	content, err := os.ReadFile(absPath)
	if err != nil {
		return files
	}
	files = append(files, absPath)

	dir := filepath.Dir(absPath)
	re := regexp.MustCompile(`(?m)^\s*include\s+["']([^"']+)["']`)
	matches := re.FindAllStringSubmatch(string(content), -1)

	for _, match := range matches {
		incPath := match[1]
		fullIncPath := filepath.Join(dir, incPath)

		if strings.ContainsAny(incPath, "*?[") {
			globMatches, err := filepath.Glob(fullIncPath)
			if err == nil {
				for _, g := range globMatches {
					files = append(files, parseBeancountIncludes(g, visited)...)
				}
			}
		} else {
			files = append(files, parseBeancountIncludes(fullIncPath, visited)...)
		}
	}

	return files
}

var journalIncludePattern = regexp.MustCompile(`(?m)^\s*include\s+(?:"([^"]+)"|'([^']+)'|(\S+))(?:\s*[;#].*)?\s*$`)

// journalFiles walks the journal's include directives. Ledger and hledger
// both resolve includes relative to the including file and support globs, so
// parsing the directives directly works for both dialects without requiring
// the ledger binary to expose a `files` command.
func journalFiles(journalPath string) []string {
	files := parseJournalIncludes(journalPath, make(map[string]bool))
	if len(files) == 0 {
		return []string{journalPath}
	}
	return files
}

func parseJournalIncludes(journalPath string, visited map[string]bool) []string {
	absPath, err := filepath.Abs(journalPath)
	if err != nil {
		absPath = journalPath
	}
	absPath = filepath.Clean(absPath)
	if visited[absPath] {
		return nil
	}
	visited[absPath] = true

	var files []string
	content, err := os.ReadFile(absPath)
	if err != nil {
		return files
	}
	files = append(files, absPath)

	dir := filepath.Dir(absPath)
	for _, match := range journalIncludePattern.FindAllStringSubmatch(string(content), -1) {
		include := match[1]
		if include == "" {
			include = match[2]
		}
		if include == "" {
			include = match[3]
		}
		include = expandIncludePath(include)
		if include == "" {
			continue
		}

		fullPath := include
		if !filepath.IsAbs(fullPath) {
			fullPath = filepath.Join(dir, include)
		}

		if strings.ContainsAny(include, "*?[") {
			globbed, err := filepath.Glob(fullPath)
			if err != nil {
				continue
			}
			for _, path := range globbed {
				files = append(files, parseJournalIncludes(path, visited)...)
			}
			continue
		}

		files = append(files, parseJournalIncludes(fullPath, visited)...)
	}
	return files
}

func expandIncludePath(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func splitLedgerFiles(output string) []string {
	var files []string
	for line := range strings.SplitSeq(utils.Dos2Unix(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}

var amountParser = regexp.MustCompile(`^(-?[0-9.,]+(?:[Ee]-?[0-9]+)?)([^\d,.-]+|\s*"[^"]+")$|([^\d,.-]+|\s*"[^"]+"\s*)(-?[0-9.,]+(?:[Ee]-?[0-9]+)?)$`)

func parseAmount(amount string) (string, decimal.Decimal, error) {
	match := amountParser.FindStringSubmatch(amount)
	if len(match) == 0 {
		log.Errorf("Could not parse amount: <%s>", amount)
		return "", decimal.Zero, fmt.Errorf("Could not parse amount: <%s>", amount)
	}

	if match[1] != "" {
		value, err := decimal.NewFromString(normalizeNumericToken(match[1]))
		return utils.UnQuote(strings.Trim(match[2], " ")), value, err

	}
	value, err := decimal.NewFromString(normalizeNumericToken(match[4]))
	return utils.UnQuote(strings.Trim(match[3], " ")), value, err

}

func normalizeNumericToken(token string) string {
	token = strings.TrimSpace(token)

	exponentIndex := strings.IndexAny(token[1:], "Ee")
	exponent := ""
	if exponentIndex >= 0 {
		exponentIndex++
		exponent = token[exponentIndex:]
		token = token[:exponentIndex]
	}

	switch {
	case strings.Contains(token, ",") && strings.Contains(token, "."):
		if strings.LastIndex(token, ",") > strings.LastIndex(token, ".") {
			return normalizeWithDecimalSeparator(token, ",") + exponent
		}
		return normalizeWithDecimalSeparator(token, ".") + exponent
	case strings.Contains(token, ","):
		if hasThousandsGrouping(strings.Split(token, ",")) {
			return strings.ReplaceAll(token, ",", "") + exponent
		}
		return normalizeWithDecimalSeparator(token, ",") + exponent
	case strings.Count(token, ".") > 1:
		if hasThousandsGrouping(strings.Split(token, ".")) {
			return strings.ReplaceAll(token, ".", "") + exponent
		}
		return normalizeWithDecimalSeparator(token, ".") + exponent
	default:
		return token + exponent
	}
}

func normalizeWithDecimalSeparator(token string, separator string) string {
	index := strings.LastIndex(token, separator)
	integerPart := strings.NewReplacer(",", "", ".", "").Replace(token[:index])
	fractionPart := strings.NewReplacer(",", "", ".", "").Replace(token[index+1:])
	return integerPart + "." + fractionPart
}

func hasThousandsGrouping(groups []string) bool {
	if len(groups) <= 1 {
		return false
	}

	western := true
	for _, group := range groups[1:] {
		if len(group) != 3 {
			western = false
			break
		}
	}
	if western {
		return true
	}

	if len(groups[len(groups)-1]) != 3 {
		return false
	}

	for _, group := range groups[1 : len(groups)-1] {
		if len(group) != 2 {
			return false
		}
	}

	return true
}

func execLedgerCommand(journalPath string, flags []string) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	const (
		Date = iota
		Payee
		Account
		Commodity
		Quantity
		Amount
		FileName
		SequenceID
		Status
		TransactionBeginLine
		TransactionEndLine
		LotPrice
		LotCommodity
		TagRecurring
		TagPeriod
		Note
		TransactionNote
		TaxCategory
		TaxCategoryLegacy
		Virtual
	)
	args := append(append([]string{"--args-only", "-f", journalPath}, flags...), "csv", "--csv-format", "%(quoted(date)),%(quoted(payee)),%(quoted(display_account)),%(quoted(commodity(scrub(display_amount)))),%(quoted(quantity(scrub(display_amount)))),%(quoted(quantity(scrub(market(amount,date,'"+config.DefaultCurrency()+"') * 100000000)))),%(quoted(xact.filename)),%(quoted(xact.id)),%(quoted(cleared ? \"*\" : (pending ? \"!\" : \"\"))),%(quoted(xact.beg_line)),%(quoted(xact.end_line)),%(quoted(quantity(lot_price(amount)))),%(quoted(commodity(lot_price(amount)))),%(quoted(tag('Recurring'))),%(quoted(tag('Period'))),%(quoted(note)),%(quoted(xact.note)),%(quoted(tag('tax_category'))),%(quoted(tag('TaxRelevant'))),%(quoted(virtual ? \"1\" : \"\"))\n")

	ledgerPath, err := binary.LedgerBinaryPath()
	if err != nil {
		return postings, err
	}

	var output, error bytes.Buffer
	err = utils.Exec(ledgerPath, &output, &error, args...)
	if err != nil {
		log.Error(error.String())
		return nil, err
	}

	// https://github.com/ledger/ledger/issues/2007
	fixedOutput := bytes.ReplaceAll(output.Bytes(), []byte(`\"`), []byte(`""`))
	reader := csv.NewReader(bytes.NewBuffer(fixedOutput))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	records = filterVirtualLedgerRecords(records, Virtual)

	dir := filepath.Dir(config.GetJournalPath())

	for _, record := range records {
		date, err := time.ParseInLocation("2006/01/02", record[Date], config.TimeZone())
		if err != nil {
			return nil, err
		}

		quantity, err := decimal.NewFromString(record[Quantity])
		if err != nil {
			return nil, err
		}

		var amount decimal.Decimal
		amountAvailable := false

		lotString := record[LotPrice]
		if lotString != "" && lotString != "0" {
			lotAmount, err := decimal.NewFromString(record[LotPrice])
			if err != nil {
				return nil, err
			}

			lotCurrency := utils.UnQuote(record[LotCommodity])
			if lotCurrency == config.DefaultCurrency() {
				amount = lotAmount.Mul(quantity)
				amountAvailable = true
			}
		}

		if !amountAvailable {
			amount, err = decimal.NewFromString(record[Amount])
			if err != nil {
				return nil, err
			}
			amount = amount.Div(decimal.NewFromInt(100000000))
		}

		if record[Payee] == "Budget transaction" {
			amount = amount.Neg()
		}

		namespace := uuid.Must(uuid.FromString("45964a1b-b24c-4a73-835a-9335a7aa7de5"))
		var transactionID string
		var fileName string
		var forecast bool

		if record[Payee] == "Budget transaction" || record[Payee] == "Forecast transaction" {
			transactionID = uuid.NewV5(namespace, record[Date]+":"+record[Payee]).String()
			forecast = true
		} else {
			fileName, err = filepath.Rel(dir, record[FileName])
			if err != nil {
				return nil, err
			}

			transactionID = uuid.NewV5(namespace, fileName+":"+record[SequenceID]).String()
			forecast = false
		}

		var status string
		if record[Status] == "*" {
			status = "cleared"
		} else if record[Status] == "!" {
			status = "pending"
		} else {
			status = "unmarked"
		}

		transactionBeginLine, err := strconv.ParseUint(record[TransactionBeginLine], 10, 64)
		if err != nil {
			return nil, err
		}

		transactionEndLine, err := strconv.ParseUint(record[TransactionEndLine], 10, 64)
		if err != nil {
			return nil, err
		}

		var tagRecurring string
		if record[TagRecurring] != "" {
			tagRecurring = record[TagRecurring]
		}

		var tagPeriod string
		if record[TagPeriod] != "" {
			tagPeriod = record[TagPeriod]
		}

		note := record[Note]
		transactionNote := record[TransactionNote]
		if transactionNote != "" {
			note = utils.ReplaceLast(note, transactionNote, "")
		}

		posting := posting.Posting{
			Date:                 date,
			Payee:                record[Payee],
			Account:              record[Account],
			Commodity:            utils.UnQuote(record[Commodity]),
			Quantity:             quantity,
			Amount:               amount,
			TransactionID:        transactionID,
			Status:               status,
			TagRecurring:         tagRecurring,
			TagPeriod:            tagPeriod,
			TransactionBeginLine: transactionBeginLine,
			TransactionEndLine:   transactionEndLine,
			Forecast:             forecast,
			FileName:             fileName,
			Note:                 note,
			TransactionNote:      transactionNote,
			TaxCategory:          record[TaxCategory],
			TaxCategoryLegacy:    record[TaxCategoryLegacy]}
		postings = append(postings, &posting)

	}

	return postings, nil
}

type hledgerPrice struct {
	Contents struct {
		Commodity string `json:"acommodity"`
		Quantity  struct {
			Value float64 `json:"floatingPoint"`
		} `json:"aquantity"`
	} `json:"contents"`
	Tag string `json:"tag"`
}

type HLedgerPosting struct {
	Account string     `json:"paccount"`
	Comment string     `json:"pcomment"`
	Tags    [][]string `json:"ptags"`
	Amount  []struct {
		Commodity string `json:"acommodity"`
		Quantity  struct {
			Value float64 `json:"floatingPoint"`
		} `json:"aquantity"`
		Price hledgerPrice `json:"aprice"`
		Cost  hledgerPrice `json:"acost"`
	} `json:"pamount"`
}

type HLedgerTransaction struct {
	Date        string     `json:"tdate"`
	Description string     `json:"tdescription"`
	ID          int64      `json:"tindex"`
	Status      string     `json:"tstatus"`
	Comment     string     `json:"tcomment"`
	Tags        [][]string `json:"ttags"`
	TSourcePos  []struct {
		SourceColumn uint64 `json:"sourceColumn"`
		SourceLine   uint64 `json:"sourceLine"`
		SourceName   string `json:"sourceName"`
	} `json:"tsourcepos"`
	Postings []HLedgerPosting `json:"tpostings"`
}

func execHLedgerCommand(journalPath string, prices []price.Price, flags []string) ([]*posting.Posting, error) {
	var postings []*posting.Posting

	path, err := binary.LookPath("hledger")
	if err != nil {
		return nil, err
	}

	args := append([]string{"-f", journalPath, "--auto", "print", "-Ojson"}, flags...)

	var output, error bytes.Buffer
	err = utils.Exec(path, &output, &error, args...)
	if err != nil {
		log.Error(error.String())
		return nil, err
	}

	var transactions []HLedgerTransaction
	err = json.Unmarshal(output.Bytes(), &transactions)
	if err != nil {
		return nil, err
	}

	pricesTree := buildPricesTree(prices)
	for _, t := range transactions {
		date, err := time.ParseInLocation("2006-01-02", t.Date, config.TimeZone())
		if err != nil {
			return nil, err
		}

		for _, p := range t.Postings {
			// ignore balance assertions
			if len(p.Amount) == 0 {
				continue
			}

			ps, err := buildHLedgerPostings(p, t, pricesTree, date)
			if err != nil {
				return nil, err
			}
			postings = append(postings, ps...)

		}

	}

	return postings, nil
}

func tagValue(tags [][]string, key string) string {
	for _, tag := range tags {
		if len(tag) == 2 && tag[0] == key {
			return tag[1]
		}
	}
	return ""
}

func buildHLedgerPostings(p HLedgerPosting, t HLedgerTransaction, pricesTree map[string]*btree.BTree, date time.Time) ([]*posting.Posting, error) {
	forecast := false
	postings := []*posting.Posting{}

	var tagRecurring, tagPeriod string
	for _, tag := range t.Tags {
		if len(tag) == 2 {
			if tag[0] == "Recurring" {
				tagRecurring = tag[1]
			}

			if tag[0] == "Period" {
				tagPeriod = tag[1]
			}

			if tag[0] == "_generated-transaction" {
				forecast = true
			}
		}
	}

	for _, tag := range p.Tags {
		if len(tag) == 2 && tag[0] == "Recurring" {
			tagRecurring = tag[1]
		}

		if len(tag) == 2 && tag[0] == "Period" {
			tagPeriod = tag[1]
		}
	}

	taxCategory := tagValue(p.Tags, "tax_category")
	taxCategoryLegacy := tagValue(p.Tags, "TaxRelevant")

	dir := filepath.Dir(config.GetJournalPath())
	var fileName string
	beginLine := uint64(0)
	endLine := uint64(0)
	if len(t.TSourcePos) > 0 {
		beginLine = t.TSourcePos[0].SourceLine
		endLine = beginLine
		if len(t.TSourcePos) > 1 {
			endLine = t.TSourcePos[1].SourceLine
		}
		if !forecast {
			fileName = t.TSourcePos[0].SourceName
			if filepath.IsAbs(fileName) {
				if relativePath, err := filepath.Rel(dir, fileName); err == nil {
					fileName = relativePath
				}
			}
		}
	}

	for _, amount := range p.Amount {
		totalAmount := decimal.NewFromFloat(amount.Quantity.Value)
		totalAmountSet := false

		amountPrice := amount.Cost
		if amountPrice.Tag == "" {
			amountPrice = amount.Price
		}

		if amount.Commodity != config.DefaultCurrency() {
			if amountPrice.Contents.Quantity.Value != 0 {
				var unconvertedTotal decimal.Decimal
				if amountPrice.Tag == "TotalPrice" || amountPrice.Tag == "TotalCost" {
					unconvertedTotal = decimal.NewFromFloat(amountPrice.Contents.Quantity.Value)
				} else {
					unconvertedTotal = decimal.NewFromFloat(amountPrice.Contents.Quantity.Value).Mul(decimal.NewFromFloat(amount.Quantity.Value))
				}

				if amountPrice.Contents.Commodity != config.DefaultCurrency() {
					pr := lookupPrice(pricesTree, amount.Commodity, date)
					if !pr.Equal(decimal.Zero) {
						totalAmount = decimal.NewFromFloat(amount.Quantity.Value).Mul(pr)
						totalAmountSet = true
					}
					if !totalAmountSet {
						pr = lookupPrice(pricesTree, amountPrice.Contents.Commodity, date)
						if !pr.Equal(decimal.Zero) {
							totalAmount = unconvertedTotal.Mul(pr)
						} else {
							log.Warnf("No %s/%s rate on %s for %s; value may be misstated",
								amountPrice.Contents.Commodity, config.DefaultCurrency(), date.Format("2006-01-02"), p.Account)
						}
					}
				} else {
					totalAmount = unconvertedTotal
				}
			} else {
				pr := lookupPrice(pricesTree, amount.Commodity, date)
				if !pr.Equal(decimal.Zero) {
					totalAmount = decimal.NewFromFloat(amount.Quantity.Value).Mul(pr)
				} else {
					log.Warnf("No %s/%s rate on %s for %s; value may be misstated",
						amount.Commodity, config.DefaultCurrency(), date.Format("2006-01-02"), p.Account)
				}
			}
		}

		posting := posting.Posting{
			Date:                 date,
			Payee:                t.Description,
			Account:              p.Account,
			Commodity:            amount.Commodity,
			Quantity:             decimal.NewFromFloat(amount.Quantity.Value),
			Amount:               totalAmount,
			TransactionID:        strconv.FormatInt(t.ID, 10),
			Status:               strings.ToLower(t.Status),
			TagRecurring:         tagRecurring,
			TagPeriod:            tagPeriod,
			TaxCategory:          taxCategory,
			TaxCategoryLegacy:    taxCategoryLegacy,
			TransactionBeginLine: beginLine,
			TransactionEndLine:   endLine,
			Forecast:             forecast,
			FileName:             fileName,
			Note:                 p.Comment,
			TransactionNote:      t.Comment}
		postings = append(postings, &posting)
	}

	return postings, nil
}

func buildPricesTree(prices []price.Price) map[string]*btree.BTree {
	pricesTree := make(map[string]*btree.BTree)
	for _, price := range prices {
		if pricesTree[price.CommodityName] == nil {
			pricesTree[price.CommodityName] = btree.New(2)
		}

		pricesTree[price.CommodityName].ReplaceOrInsert(price)
	}

	return pricesTree
}

func lookupPrice(pricesTree map[string]*btree.BTree, commodity string, date time.Time) decimal.Decimal {
	pt := pricesTree[commodity]
	if pt != nil {
		pc := utils.BTreeDescendFirstLessOrEqual(pt, price.Price{Date: date})
		if !pc.Value.Equal(decimal.Zero) {
			return pc.Value
		}
	}

	return decimal.Zero
}
