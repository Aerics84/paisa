package mutualfund

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/mutualfund/scheme"
	log "github.com/sirupsen/logrus"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

func GetSchemes() ([]*scheme.Scheme, error) {
	log.Info("Fetching Mutual Fund Scheme list from AMFI Website")
	resp, err := httpClient.Get("https://portal.amfiindia.com/DownloadSchemeData_Po.aspx?mf=0")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("AMFI returned status %d", resp.StatusCode)
	}

	reader := csv.NewReader(io.LimitReader(resp.Body, 64<<20))
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var schemes []*scheme.Scheme
	for _, record := range records[1:] {
		if len(record) < 6 {
			continue
		}
		scheme := scheme.Scheme{AMC: record[0], Code: record[1], Name: record[2], Type: record[3], Category: record[4], NAVName: record[5]}
		schemes = append(schemes, &scheme)
	}
	if len(schemes) == 0 {
		return nil, fmt.Errorf("AMFI returned no usable scheme rows")
	}
	return schemes, nil
}
