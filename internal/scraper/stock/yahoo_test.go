package stock

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func loadYahooTestConfig(t *testing.T) {
	t.Helper()

	loadYahooTestConfigWithCurrency(t, "EUR")
}

func loadYahooTestConfigWithCurrency(t *testing.T, currency string) {
	t.Helper()

	err := config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
default_currency: `+currency+`
time_zone: Europe/Berlin
`), "")
	require.NoError(t, err)
}

func yahooJSONResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func yahooChartJSON(currency string, dates []string, closes []float64) string {
	timestamps := make([]string, len(dates))
	closeValues := make([]string, len(closes))
	for i, date := range dates {
		parsed, err := time.Parse("2006-01-02", date)
		if err != nil {
			panic(err)
		}
		timestamps[i] = fmt.Sprintf("%d", parsed.Unix())
	}

	for i, close := range closes {
		closeValues[i] = fmt.Sprintf("%.6f", close)
	}

	return fmt.Sprintf(`{
		"chart": {
			"result": [{
				"timestamp": [%s],
				"indicators": { "quote": [{ "close": [%s] }] },
				"meta": { "currency": %q }
			}]
		}
	}`, strings.Join(timestamps, ", "), strings.Join(closeValues, ", "), currency)
}

// yahooTestTransport answers the cookie and crumb endpoints so tests that
// only care about chart requests don't have to model the auth handshake.
func yahooTestTransport(handler roundTripFunc) http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case yahooCookieURL:
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Set-Cookie": []string{"TEST=1; Path=/"}},
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		case yahooCrumbURL:
			return yahooJSONResponse("test-crumb"), nil
		default:
			return handler(req)
		}
	})
}

func TestGetHistoryReturnsErrorForEmptyYahooResult(t *testing.T) {
	loadYahooTestConfig(t)

	previousClient := yahooHTTPClient
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
	})

	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Body: io.NopCloser(strings.NewReader(`{
				"chart": {
					"result": []
				}
			}`)),
		}, nil
	})}

	_, err := GetHistory("MISSING", "Missing Asset")
	require.Error(t, err)
	require.Contains(t, err.Error(), "empty yahoo result for MISSING")
}

func TestGetHistoryTrimsPricesBeforeExchangeHistory(t *testing.T) {
	loadYahooTestConfig(t)

	previousClient := yahooHTTPClient
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
	})

	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.String(), "/AAPL?"):
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2024-01-01", "2024-01-02", "2024-01-03"}, []float64{100, 110, 120})), nil
		case strings.Contains(req.URL.String(), "/USDEUR=X?"):
			return yahooJSONResponse(yahooChartJSON("EUR", []string{"2024-01-02", "2024-01-03"}, []float64{0.9, 0.8})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	prices, err := GetHistory("AAPL", "Apple")
	require.NoError(t, err)
	require.Len(t, prices, 2)
	require.Equal(t, "2024-01-02", prices[0].Date.Format("2006-01-02"))
	require.True(t, prices[0].Value.Equal(decimal.RequireFromString("99")))
	require.Equal(t, "2024-01-03", prices[1].Date.Format("2006-01-02"))
	require.True(t, prices[1].Value.Equal(decimal.RequireFromString("96")))
}

func TestGetHistoryReturnsErrorWhenExchangeHistoryIsEmpty(t *testing.T) {
	loadYahooTestConfig(t)

	previousClient := yahooHTTPClient
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
	})

	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.String(), "/AAPL?"):
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2024-01-01"}, []float64{100})), nil
		case strings.Contains(req.URL.String(), "/USDEUR=X?"):
			return yahooJSONResponse(yahooChartJSON("EUR", []string{}, []float64{})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	_, err := GetHistory("AAPL", "Apple")
	require.Error(t, err)
	require.Contains(t, err.Error(), "missing yahoo exchange rate data for USD")
}

func TestGetHistoryReturnsErrorWhenAllPricesPrecedeExchangeHistory(t *testing.T) {
	loadYahooTestConfig(t)

	previousClient := yahooHTTPClient
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
	})

	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.String(), "/AAPL?"):
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2024-01-01", "2024-01-02"}, []float64{100, 110})), nil
		case strings.Contains(req.URL.String(), "/USDEUR=X?"):
			return yahooJSONResponse(yahooChartJSON("EUR", []string{"2024-01-03"}, []float64{0.9})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	_, err := GetHistory("AAPL", "Apple")
	require.Error(t, err)
	require.Contains(t, err.Error(), "no importable yahoo price history for AAPL after trimming prices before first USD/EUR exchange rate on 2024-01-03")
}

func TestGetHistoryKeepsSameCurrencyHistoryUnchanged(t *testing.T) {
	loadYahooTestConfig(t)

	previousClient := yahooHTTPClient
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
	})

	requests := 0
	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		switch {
		case strings.Contains(req.URL.String(), "/BMW.DE?"):
			return yahooJSONResponse(yahooChartJSON("EUR", []string{"2024-01-01", "2024-01-02"}, []float64{10, 11})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	prices, err := GetHistory("BMW.DE", "BMW")
	require.NoError(t, err)
	require.Len(t, prices, 2)
	require.Equal(t, 1, requests)
	require.True(t, prices[0].Value.Equal(decimal.RequireFromString("10")))
	require.True(t, prices[1].Value.Equal(decimal.RequireFromString("11")))
}

func TestGetHistoryTrimsForeignCurrencyHistoryForNonEURDefault(t *testing.T) {
	loadYahooTestConfigWithCurrency(t, "INR")

	previousClient := yahooHTTPClient
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
	})

	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.String(), "/AAPL?"):
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2024-01-01", "2024-01-02"}, []float64{100, 110})), nil
		case strings.Contains(req.URL.String(), "/USDINR=X?"):
			return yahooJSONResponse(yahooChartJSON("INR", []string{"2024-01-02"}, []float64{80})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	prices, err := GetHistory("AAPL", "Apple")
	require.NoError(t, err)
	require.Len(t, prices, 1)
	require.Equal(t, "2024-01-02", prices[0].Date.Format("2006-01-02"))
	require.True(t, prices[0].Value.Equal(decimal.RequireFromString("8800")))
}

func TestYahooResultUnmarshalJSON(t *testing.T) {
	for _, tc := range []struct {
		name       string
		timestamps string
		closes     string
		wantDates  []int64
		wantCloses []float64
	}{
		{
			name:       "preserve numeric zero",
			timestamps: "[100,200,300]",
			closes:     "[10,0,20]",
			wantDates:  []int64{100, 200, 300},
			wantCloses: []float64{10, 0, 20},
		},
		{
			name:       "drop leading middle and trailing nulls",
			timestamps: "[100,200,300,400,500]",
			closes:     "[null,10,null,20,null]",
			wantDates:  []int64{200, 400},
			wantCloses: []float64{10, 20},
		},
		{
			name:       "all null",
			timestamps: "[100,200]",
			closes:     "[null,null]",
			wantDates:  []int64{},
		},
		{
			name:       "empty history",
			timestamps: "[]",
			closes:     "[]",
			wantDates:  []int64{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fmt.Sprintf(`{"timestamp":%s,"meta":{"currency":"INR"},"indicators":{"quote":[{"close":%s}]}}`, tc.timestamps, tc.closes)
			var result Result
			require.NoError(t, json.Unmarshal([]byte(data), &result))
			assert.Equal(t, "INR", result.Meta.Currency)
			assert.Equal(t, tc.wantDates, result.Timestamp)
			require.Len(t, result.Indicators.Quote, 1)
			require.Len(t, result.Indicators.Quote[0].Close, len(tc.wantCloses))
			for i, close := range tc.wantCloses {
				assert.Equal(t, close, result.Indicators.Quote[0].Close[i])
			}
		})
	}
}

func TestYahooResultUnmarshalJSONTrimsMismatchedArrays(t *testing.T) {
	data := `{"timestamp":[100,200],"meta":{"currency":"INR"},"indicators":{"quote":[{"close":[10]}]}}`

	var result Result
	err := json.Unmarshal([]byte(data), &result)

	require.NoError(t, err)
	require.Equal(t, []int64{100}, result.Timestamp)
	require.Equal(t, []float64{10}, result.Indicators.Quote[0].Close)
}

func TestNormalizeYahooCurrency(t *testing.T) {
	for _, tc := range []struct {
		in    string
		want  string
		scale float64
	}{
		{"GBp", "GBP", 0.01},
		{"GBX", "GBP", 0.01},
		{"GBP", "GBP", 1},
		{"USD", "USD", 1},
	} {
		got, scale := normalizeYahooCurrency(tc.in)
		assert.Equal(t, tc.want, got)
		assert.Equal(t, tc.scale, scale)
	}
}

func TestGetHistoryConvertsGBpToGBP(t *testing.T) {
	loadYahooTestConfig(t) // DefaultCurrency EUR
	previous := yahooHTTPClient
	t.Cleanup(func() { yahooHTTPClient = previous })
	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.String(), "/VOD.L?"):
			return yahooJSONResponse(yahooChartJSON("GBp", []string{"2024-01-02"}, []float64{100})), nil
		case strings.Contains(req.URL.String(), "/GBPEUR=X?"):
			return yahooJSONResponse(yahooChartJSON("EUR", []string{"2024-01-02"}, []float64{1.2})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	prices, err := GetHistory("VOD.L", "Vodafone")
	require.NoError(t, err)
	require.Len(t, prices, 1)
	assert.True(t, prices[0].Value.Equal(decimal.RequireFromString("1.2")))
}

func TestGetTickerUsesCrumb(t *testing.T) {
	loadYahooTestConfig(t)
	previousClient := yahooHTTPClient
	previousCookieURL, previousCrumbURL := yahooCookieURL, yahooCrumbURL
	previousSession := yahooSessionState
	yahooCookieURL, yahooCrumbURL = "https://example.test/cookie", "https://example.test/crumb"
	yahooSessionState = newYahooSession()
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
		yahooCookieURL, yahooCrumbURL = previousCookieURL, previousCrumbURL
		yahooSessionState = previousSession
	})

	var sawCrumb bool
	yahooHTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.URL.String() == yahooCookieURL:
			return &http.Response{StatusCode: 200, Header: http.Header{"Set-Cookie": []string{"A=1; Path=/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		case req.URL.String() == yahooCrumbURL:
			return yahooJSONResponse("crumb123"), nil
		case strings.Contains(req.URL.String(), "/AAPL?"):
			sawCrumb = strings.Contains(req.URL.RawQuery, "crumb=crumb123")
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2024-01-02"}, []float64{100})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	_, err := getTicker("AAPL")
	require.NoError(t, err)
	assert.True(t, sawCrumb)
}

func TestGetCrumbSendsBrowserUserAgent(t *testing.T) {
	loadYahooTestConfig(t)
	previousClient := yahooHTTPClient
	previousCookieURL, previousCrumbURL := yahooCookieURL, yahooCrumbURL
	previousSession := yahooSessionState
	yahooCookieURL, yahooCrumbURL = "https://example.test/cookie", "https://example.test/crumb"
	yahooSessionState = newYahooSession()
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
		yahooCookieURL, yahooCrumbURL = previousCookieURL, previousCrumbURL
		yahooSessionState = previousSession
	})

	userAgents := []string{}
	yahooHTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		userAgents = append(userAgents, req.Header.Get("User-Agent"))
		switch req.URL.String() {
		case yahooCookieURL:
			return &http.Response{StatusCode: 200, Header: http.Header{"Set-Cookie": []string{"A=1; Path=/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		case yahooCrumbURL:
			return yahooJSONResponse("crumb123"), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	crumb, err := yahooSessionState.getCrumb(false)
	require.NoError(t, err)
	assert.Equal(t, "crumb123", crumb)
	require.Len(t, userAgents, 2)
	for _, userAgent := range userAgents {
		assert.Contains(t, UserAgents, userAgent, "yahoo handshake must not use the default Go user agent")
	}
}

func TestGetHistorySinceUsesPeriodRange(t *testing.T) {
	loadYahooTestConfig(t)

	previousClient := yahooHTTPClient
	t.Cleanup(func() { yahooHTTPClient = previousClient })

	var chartURL string
	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.String(), "/AAPL?") {
			chartURL = req.URL.String()
			return yahooJSONResponse(yahooChartJSON("EUR", []string{"2026-11-20", "2026-11-21"}, []float64{100, 101})), nil
		}
		t.Fatalf("unexpected request: %s", req.URL.String())
		return nil, nil
	})}

	prices, err := GetHistorySince("AAPL", "Apple", time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, prices, 2)
	assert.Contains(t, chartURL, "period1=")
	assert.Contains(t, chartURL, "period2=")
	assert.NotContains(t, chartURL, "range=50y")
}

func TestGetHistorySinceUsesSamePeriodRangeForExchangeTicker(t *testing.T) {
	loadYahooTestConfigWithCurrency(t, "INR")

	previousClient := yahooHTTPClient
	t.Cleanup(func() { yahooHTTPClient = previousClient })

	var stockURL, exchangeURL string
	yahooHTTPClient = &http.Client{Transport: yahooTestTransport(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(req.URL.String(), "/AAPL?"):
			stockURL = req.URL.String()
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2026-11-20"}, []float64{100})), nil
		case strings.Contains(req.URL.String(), "/USDINR=X?"):
			exchangeURL = req.URL.String()
			return yahooJSONResponse(yahooChartJSON("INR", []string{"2026-11-20"}, []float64{80})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	since := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	_, err := GetHistorySince("AAPL", "Apple", since)
	require.NoError(t, err)
	require.NotEmpty(t, stockURL)
	require.NotEmpty(t, exchangeURL)
	for _, chartURL := range []string{stockURL, exchangeURL} {
		assert.Contains(t, chartURL, fmt.Sprintf("period1=%d", since.Unix()))
		assert.Contains(t, chartURL, "period2=")
		assert.NotContains(t, chartURL, "range=50y")
	}
}

func TestGetTickerRefreshesCrumbOnUnauthorized(t *testing.T) {
	loadYahooTestConfig(t)
	previousClient := yahooHTTPClient
	previousCookieURL, previousCrumbURL := yahooCookieURL, yahooCrumbURL
	previousSession := yahooSessionState
	yahooCookieURL, yahooCrumbURL = "https://example.test/cookie", "https://example.test/crumb"
	yahooSessionState = newYahooSession()
	t.Cleanup(func() {
		yahooHTTPClient = previousClient
		yahooCookieURL, yahooCrumbURL = previousCookieURL, previousCrumbURL
		yahooSessionState = previousSession
	})

	crumbCalls := 0
	chartCalls := 0
	yahooHTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.URL.String() == yahooCookieURL:
			return &http.Response{StatusCode: 200, Header: http.Header{"Set-Cookie": []string{"A=1; Path=/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		case req.URL.String() == yahooCrumbURL:
			crumbCalls++
			return yahooJSONResponse(fmt.Sprintf("crumb%d", crumbCalls)), nil
		case strings.Contains(req.URL.String(), "/AAPL?"):
			chartCalls++
			if chartCalls == 1 {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return yahooJSONResponse(yahooChartJSON("USD", []string{"2024-01-02"}, []float64{100})), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	_, err := getTicker("AAPL")
	require.NoError(t, err)
	assert.Equal(t, 2, crumbCalls)
	assert.Equal(t, 2, chartCalls)
}
