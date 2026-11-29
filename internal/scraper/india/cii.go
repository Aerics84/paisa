package india

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/cii"
	log "github.com/sirupsen/logrus"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

func GetCostInflationIndex() ([]*cii.CII, error) {
	log.Info("Fetching Cost Inflation Index from FinBodhi")
	resp, err := httpClient.Get("https://india.finbodhi.com/api/cii/v2.json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("CII provider returned status %d", resp.StatusCode)
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}

	type CII struct {
		FinancialYear      string `json:"financial_year"`
		CostInflationIndex uint   `json:"cost_inflation_index"`
	}
	type Result struct {
		Data []CII
	}

	var result Result
	err = json.Unmarshal(respBytes, &result)
	if err != nil {
		return nil, err
	}

	var ciis []*cii.CII
	for _, s := range result.Data {
		if s.FinancialYear == "" || s.CostInflationIndex == 0 {
			continue
		}
		c := cii.CII{FinancialYear: s.FinancialYear, CostInflationIndex: s.CostInflationIndex}
		ciis = append(ciis, &c)
	}
	if len(ciis) == 0 {
		return nil, fmt.Errorf("CII provider returned no usable rows")
	}
	return ciis, nil
}
