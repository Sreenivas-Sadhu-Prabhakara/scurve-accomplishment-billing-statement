package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/scurve-accomplishment-billing-statement/internal/scurve"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := OpenStore(tempData(t))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	return httptest.NewServer(NewServer(store, ui))
}

func do(t *testing.T, ts *httptest.Server, method, path string, body any) (int, []byte) {
	t.Helper()
	var r *http.Request
	if body != nil {
		buf, _ := json.Marshal(body)
		r, _ = http.NewRequest(method, ts.URL+path, bytes.NewReader(buf))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r, _ = http.NewRequest(method, ts.URL+path, nil)
	}
	resp, err := ts.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := new(bytes.Buffer)
	out.ReadFrom(resp.Body)
	return resp.StatusCode, out.Bytes()
}

func TestAPIEndToEnd(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	// Set up the contract.
	if code, b := do(t, ts, "PUT", "/api/project", map[string]any{
		"name": "DPWH road", "contractId": "C-1", "government": true,
		"advertisedDate": "2026-06-01", "currency": "PHP",
		"retentionPct": "10", "retentionReleasePct": "50", "advanceAmount": "750000.00",
	}); code != 200 {
		t.Fatalf("put project: %d %s", code, b)
	}

	// Add the three golden items.
	type ir = map[string]any
	for _, it := range []ir{
		{"itemNo": "B.3(1)", "description": "Earthworks", "unit": "cu.m", "contractQty": "2,000", "unitPrice": "350.00"},
		{"itemNo": "B.5", "description": "Subbase", "unit": "cu.m", "contractQty": "1500", "unitPrice": "1,200.00"},
		{"itemNo": "B.9", "description": "Pavement", "unit": "sq.m", "contractQty": "1000", "unitPrice": "2500"},
	} {
		if code, b := do(t, ts, "PUT", "/api/item", it); code != 200 {
			t.Fatalf("put item %v: %d %s", it, code, b)
		}
	}

	// Read state and find the item ids.
	_, b := do(t, ts, "GET", "/api/state", nil)
	var st stateResponse
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatalf("state: %v\n%s", err, b)
	}
	if st.ContractAmt != 500000000 {
		t.Fatalf("contract amount = %s, want 5,000,000.00", scurve.FormatMoney(st.ContractAmt))
	}
	ids := map[string]int{}
	for _, it := range st.Items {
		ids[it.ItemNo] = it.ID
	}

	// Record billing 1.
	if code, b := do(t, ts, "POST", "/api/billing", map[string]any{
		"periodNo": 1, "periodEnding": "2027-01-31",
		"cumulative": map[string]string{
			itoa(ids["B.3(1)"]): "800", itoa(ids["B.5"]): "300", itoa(ids["B.9"]): "0",
		},
	}); code != 200 {
		t.Fatalf("post billing: %d %s", code, b)
	}

	_, b = do(t, ts, "GET", "/api/state", nil)
	json.Unmarshal(b, &st)
	if len(st.Schedule) != 1 {
		t.Fatalf("schedule has %d billings, want 1", len(st.Schedule))
	}
	v := st.Schedule[0]
	if v.CumulativeValue != 64000000 || v.AmountDueThisBilling != 48000000 {
		t.Fatalf("billing 1 cumulative %s / due %s, want 640,000.00 / 480,000.00",
			scurve.FormatMoney(v.CumulativeValue), scurve.FormatMoney(v.AmountDueThisBilling))
	}
	if !v.Draft {
		t.Error("the billing should be DRAFT until the project figures are confirmed")
	}

	// Export the SWA and the cover.
	code, swa := do(t, ts, "GET", "/api/swa.csv?seq="+itoa(v.Seq), nil)
	if code != 200 || !strings.Contains(string(swa), "OWN WORKING LAYOUT") {
		t.Fatalf("swa export: %d\n%s", code, swa)
	}
	code, cover := do(t, ts, "GET", "/api/cover.csv?seq="+itoa(v.Seq), nil)
	if code != 200 || !strings.Contains(string(cover), "AMOUNT DUE THIS BILLING") {
		t.Fatalf("cover export: %d\n%s", code, cover)
	}
}

func TestAPIRejectsMangledMoney(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	// A quantity "1,00,00" must be refused, not silently turned into 10,000.
	code, b := do(t, ts, "PUT", "/api/item", map[string]any{
		"itemNo": "Z", "description": "d", "unit": "lot", "contractQty": "1,00,00", "unitPrice": "100",
	})
	if code == 200 {
		t.Fatalf("a mangled quantity was accepted: %s", b)
	}
}

func TestAPIGoverningLawUnknownWithoutDate(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	do(t, ts, "PUT", "/api/project", map[string]any{"name": "x", "government": true, "advertisedDate": ""})
	_, b := do(t, ts, "GET", "/api/state", nil)
	var st stateResponse
	json.Unmarshal(b, &st)
	if st.Project.GoverningLawKnown {
		t.Error("the governing law should be unknown for a government project with no advertisement date")
	}
}

func itoa(n int) string {
	buf := [20]byte{}
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
