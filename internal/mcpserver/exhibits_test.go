package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/lucasgoveia/stock-portfolio/internal/marketdata"
)

type appleTransport struct{}

func (appleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	const dir = "/Archives/edgar/data/320193/000032019326000024/"
	var file, mime string
	switch req.URL.Path {
	case "/submissions/CIK0000320193.json":
		file, mime = "submissions_AAPL_filings.json", "application/json"
	case dir + "index.json":
		file, mime = "filing_index_AAPL_8K.json", "application/json"
	case dir + "a8-kex991q4202609262026.htm":
		file, mime = "filing_AAPL_8K_ex991.htm", "text/html"
	default:
		return nil, errors.New("no fixture for this filing")
	}
	body, err := os.Open("../marketdata/testdata/edgar/" + file)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {mime}}, Body: body}, nil
}

func TestListAndReadEarningsExhibit(t *testing.T) {
	h := newHarness(t)
	h.srv.d.US = marketdata.NewEDGAR(&http.Client{Transport: appleTransport{}}, "", "", "")
	list := h.ok("list_filings", map[string]any{"ticker": "AAPL", "market": "US", "cik": "320193"})[0]
	const dir = "https://www.sec.gov/Archives/edgar/data/320193/000032019326000024/"
	const exhibit = dir + "a8-kex991q4202609262026.htm"
	if !strings.Contains(list, dir+"aapl-20261102.htm") || !strings.Contains(list, exhibit) || !strings.Contains(list, "8-K exhibit 99.1") {
		t.Fatalf("want cover and exhibit in list: %s", list)
	}
	out := h.ok("read_filing", map[string]any{"url": exhibit})
	if !strings.Contains(out[1], "reports fourth quarter results") || !strings.HasPrefix(out[1], "<untrusted_document") {
		t.Fatalf("expected the wrapped release, got %.250s", out[1])
	}
}

type foreignFilings struct{ fakeUS }

func (foreignFilings) RecentFilings(context.Context, string, []string, int) ([]marketdata.Filing, error) {
	return []marketdata.Filing{
		{Form: "6-K", URL: "release"},
		{Form: "6-K", URL: "no-exhibit"},
		{Form: "8-K", URL: "unavailable", Items: "2.02,9.01"},
		{Form: "8-K", URL: "other", Items: "5.02,9.01"},
	}, nil
}

func (foreignFilings) Exhibit99(_ context.Context, f marketdata.Filing) (string, error) {
	switch f.URL {
	case "no-exhibit":
		return "", nil
	case "unavailable":
		return "", errors.New("index unavailable")
	}
	return f.URL + "/ex99.htm", nil
}

func TestExhibitsKeepPrimaryDocuments(t *testing.T) {
	h := newHarness(t)
	h.srv.d.US = &foreignFilings{}
	items, err := h.srv.listFilings(context.Background(), target{Market: "US", CIK: "1", Known: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 || items[0].URL != "release" || items[1].URL != "release/ex99.htm" ||
		items[2].URL != "no-exhibit" || items[2].Note != "" || items[3].URL != "unavailable" ||
		items[3].Note == "" || items[4].URL != "other" {
		t.Fatalf("unexpected filings: %+v", items)
	}
}
