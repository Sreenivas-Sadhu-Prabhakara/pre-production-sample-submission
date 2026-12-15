package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/pre-production-sample-submission/internal/sampling"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return NewServer(store, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!doctype html>")}})
}

func call(t *testing.T, s *Server, method, path string, body any) (int, []byte) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func mustCall(t *testing.T, s *Server, method, path string, body any, want int) []byte {
	t.Helper()
	code, raw := call(t, s, method, path, body)
	if code != want {
		t.Fatalf("%s %s: got %d want %d — %s", method, path, code, want, raw)
	}
	return raw
}

// TestAPIWalksAnOrderThroughSampling drives the whole API the interface uses.
func TestAPIWalksAnOrderThroughSampling(t *testing.T) {
	s := testServer(t)

	mustCall(t, s, "GET", "/api/state", nil, http.StatusOK)

	raw := mustCall(t, s, "POST", "/api/order", map[string]any{
		"buyer": "Northwind Apparel", "po": "PO-4471", "style": "NW-2210",
		"shipOn": "2026-09-15", "pieces": 6000,
		"required": []string{"fit", "pp"},
	}, http.StatusCreated)
	var created sampling.Order
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if created.ID == "" {
		t.Fatalf("an order needs an identifier: %s", raw)
	}

	// A request cannot smuggle entries into the register.
	code, _ := call(t, s, "POST", "/api/order", map[string]any{
		"buyer": "X", "style": "Y", "events": []any{map[string]any{"kind": "decision"}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("a create carrying its own entries must be refused, got %d", code)
	}

	order := "?order=" + created.ID
	mustCall(t, s, "POST", "/api/entry"+order, map[string]any{
		"kind": "logged", "type": "fit", "on": "2026-06-01"}, http.StatusCreated)
	mustCall(t, s, "POST", "/api/entry"+order, map[string]any{
		"kind": "dispatched", "type": "fit", "version": 1, "on": "2026-06-03",
		"courier": "DHL", "awb": "771001"}, http.StatusCreated)
	mustCall(t, s, "POST", "/api/entry"+order, map[string]any{
		"kind": "received", "type": "fit", "version": 1, "on": "2026-06-07", "party": "buyer"},
		http.StatusCreated)

	// An unknown sample type is refused server-side, not stored as typed.
	code, refused := call(t, s, "POST", "/api/entry"+order, map[string]any{
		"kind": "logged", "type": "— pick a sample —", "on": "2026-06-01"})
	if code != http.StatusBadRequest || !strings.Contains(string(refused), "not a sample type") {
		t.Fatalf("an unknown sample type must be refused: %d %s", code, refused)
	}

	// An approval against a version nobody submitted is refused.
	code, refused = call(t, s, "POST", "/api/entry"+order, map[string]any{
		"kind": "decision", "type": "pp", "version": 1, "on": "2026-06-10",
		"verdict": "approved", "reference": "mail"})
	if code != http.StatusBadRequest {
		t.Fatalf("a decision on an unlogged version must be refused: %d %s", code, refused)
	}

	raw = mustCall(t, s, "GET", "/api/board"+order+"&asOf=2026-06-30", nil, http.StatusOK)
	var board sampling.OrderBoard
	if err := json.Unmarshal(raw, &board); err != nil {
		t.Fatalf("unmarshal board: %v", err)
	}
	if board.Bulk.Released {
		t.Fatalf("no seal has been recorded, so bulk is not released")
	}
	if len(board.Blockers) != 2 {
		t.Fatalf("the fit sample is with the buyer and the PP sample is unlogged: %+v", board.Blockers)
	}
	if !board.Chain.Intact {
		t.Fatalf("the chain should verify: %+v", board.Chain.Break)
	}

	raw = mustCall(t, s, "GET", "/api/trail"+order, nil, http.StatusOK)
	if !strings.Contains(string(raw), "771001") {
		t.Fatalf("the trail should carry the AWB: %s", raw)
	}
	mustCall(t, s, "GET", "/api/verify", nil, http.StatusOK)

	// The style reference cannot be edited through the header.
	code, refused = call(t, s, "PUT", "/api/order"+order, map[string]any{
		"buyer": "Northwind Apparel", "style": "NW-2210-B"})
	if code != http.StatusBadRequest || !strings.Contains(string(refused), "style revision") {
		t.Fatalf("a style change through the header must be refused: %d %s", code, refused)
	}

	mustCall(t, s, "PUT", "/api/order"+order, map[string]any{
		"buyer": "Northwind Apparel", "season": "AW26"}, http.StatusOK)
	mustCall(t, s, "PUT", "/api/settings", map[string]any{"author": "Asha"}, http.StatusOK)

	// An order with entries against it is not deleted.
	code, _ = call(t, s, "DELETE", "/api/order"+order, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("an order with a register against it must not be deleted, got %d", code)
	}
	code, _ = call(t, s, "GET", "/api/board?order=nosuch", nil)
	if code != http.StatusNotFound {
		t.Fatalf("a missing order is a 404, got %d", code)
	}
}

// TestStoreRefusesABrokenFile — trap 11 at the front door. A register that will
// not parse must stop the tool, not start it empty: an empty order book is the
// most reassuring way this tool could lie.
func TestStoreRefusesABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte("{\"orders\": [ truncated"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatalf("a corrupt register must be reported, not silently replaced with an empty one")
	}
}

// TestStorePersistsAndReloads — the file is the register.
func TestStorePersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	var id string
	if err := store.Write(func(r *sampling.Register) error {
		order, err := r.CreateOrder(sampling.Order{Buyer: "Northwind", Style: "NW-1",
			Required: []sampling.SampleType{sampling.TypePP}})
		id = order.ID
		return err
	}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := store.Write(func(r *sampling.Register) error {
		_, err := r.Append(id, sampling.EventInput{Kind: sampling.KindLogged,
			Type: sampling.TypePP, On: sampling.MustParseDate("2026-06-01")}, "merch")
		return err
	}); err != nil {
		t.Fatalf("append: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("the register holds a buyer's correspondence and is the owner's alone: mode %o", mode)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reopened.Read(func(r *sampling.Register) {
		order, ok := r.Find(id)
		if !ok {
			t.Fatalf("the order did not survive the reload")
		}
		if result := order.Verify(); !result.Intact {
			t.Fatalf("the chain must verify after a reload: %+v", result.Break)
		}
		if order.HighestVersion(sampling.TypePP) != 1 {
			t.Fatalf("the entry did not survive the reload")
		}
	})
}
