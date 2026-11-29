package nps

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/nps/scheme"
	log "github.com/sirupsen/logrus"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

func GetSchemes() ([]*scheme.Scheme, error) {
	log.Info("Fetching NPS scheme list from FinBodhi")
	resp, err := httpClient.Get("https://nps.finbodhi.com/api/schemes.json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("NPS provider returned status %d", resp.StatusCode)
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}

	type Scheme struct {
		Id      string
		Name    string
		PFMName string `json:"pfm_name"`
	}
	type Result struct {
		Data []Scheme
	}

	var result Result
	err = json.Unmarshal(respBytes, &result)
	if err != nil {
		return nil, err
	}

	var schemes []*scheme.Scheme
	for _, s := range result.Data {
		scheme := scheme.Scheme{PFMName: s.PFMName, SchemeID: s.Id, SchemeName: s.Name}
		schemes = append(schemes, &scheme)

	}
	return schemes, nil
}
