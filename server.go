package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/pre-production-sample-submission/internal/sampling"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: the biggest thing it posts is a buyer comment.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/orders", s.handleOrders)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/trail", s.handleTrail)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)

	s.mux.HandleFunc("POST /api/order", s.handleCreateOrder)
	s.mux.HandleFunc("PUT /api/order", s.handleUpdateOrder)
	s.mux.HandleFunc("DELETE /api/order", s.handleDeleteOrder)
	s.mux.HandleFunc("POST /api/entry", s.handleAppend)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
}

// ---------- reads ----------

type vocabEntry struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Note  string `json:"note,omitempty"`
}

type stateResponse struct {
	Today    sampling.Date           `json:"today"`
	DataFile string                  `json:"dataFile"`
	Author   string                  `json:"author"`
	Types    []vocabEntry            `json:"types"`
	Parties  []vocabEntry            `json:"parties"`
	Verdicts []vocabEntry            `json:"verdicts"`
	Seals    []vocabEntry            `json:"seals"`
	Kinds    []vocabEntry            `json:"kinds"`
	Required []sampling.SampleType   `json:"defaultRequired"`
	Buyers   []string                `json:"buyers"`
	Orders   []sampling.OrderSummary `json:"orders"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{
		Today:    sampling.Today(),
		DataFile: s.store.Path(),
		Required: sampling.DefaultRequired(),
		Buyers:   []string{},
		Orders:   []sampling.OrderSummary{},
	}
	for _, t := range sampling.AllTypes() {
		out.Types = append(out.Types, vocabEntry{Value: string(t), Label: t.Label(), Note: t.Note()})
	}
	for _, p := range sampling.AllParties() {
		out.Parties = append(out.Parties, vocabEntry{Value: string(p), Label: p.Label()})
	}
	for _, v := range sampling.AllVerdicts() {
		out.Verdicts = append(out.Verdicts, vocabEntry{Value: string(v), Label: v.Label()})
	}
	for _, seal := range sampling.AllSeals() {
		out.Seals = append(out.Seals, vocabEntry{Value: string(seal), Label: seal.Label()})
	}
	for _, kind := range []sampling.EventKind{
		sampling.KindLogged, sampling.KindDispatched, sampling.KindReceived, sampling.KindHandover,
		sampling.KindComment, sampling.KindDecision, sampling.KindWaived, sampling.KindStyleRevised,
		sampling.KindNote,
	} {
		out.Kinds = append(out.Kinds, vocabEntry{Value: string(kind), Label: kind.Label()})
	}

	s.store.Read(func(register *sampling.Register) {
		out.Author = register.Author
		out.Buyers = append(out.Buyers, register.Buyers()...)
		out.Orders = append(out.Orders, register.Summaries(asOf, r.URL.Query().Get("buyer"))...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := []sampling.OrderSummary{}
	s.store.Read(func(register *sampling.Register) {
		out = append(out, register.Summaries(asOf, r.URL.Query().Get("buyer"))...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("order"))
	var out sampling.OrderBoard
	found := false
	s.store.Read(func(register *sampling.Register) {
		order, ok := register.Find(id)
		if !ok {
			return
		}
		found = true
		out = order.Board(asOf)
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no order %q on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type trailResponse struct {
	Order string               `json:"order"`
	Rows  []sampling.TrailRow  `json:"rows"`
	Chain sampling.ChainResult `json:"chain"`
}

func (s *Server) handleTrail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("order"))
	out := trailResponse{Order: id, Rows: []sampling.TrailRow{}}
	found := false
	s.store.Read(func(register *sampling.Register) {
		order, ok := register.Find(id)
		if !ok {
			return
		}
		found = true
		out.Rows = append(out.Rows, order.Trail()...)
		out.Chain = order.Verify()
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no order %q on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("order"))
	results := []sampling.ChainResult{}
	s.store.Read(func(register *sampling.Register) {
		for _, order := range register.Orders {
			if id != "" && order.ID != id {
				continue
			}
			results = append(results, order.Verify())
		}
	})
	if id != "" && len(results) == 0 {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no order %q on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, results)
}

// ---------- writes ----------

// orderRequest is the header a form may send. The identifier, the creation
// time and the register of entries are this tool's own and are deliberately
// not accepted from a request: an order's chain is only ever built by
// appending to it one validated entry at a time.
type orderRequest struct {
	Buyer       string                `json:"buyer"`
	BuyingHouse string                `json:"buyingHouse"`
	PO          string                `json:"po"`
	Style       string                `json:"style"`
	StyleName   string                `json:"styleName"`
	Season      string                `json:"season"`
	Pieces      int                   `json:"pieces"`
	ShipOn      sampling.Date         `json:"shipOn"`
	Required    []sampling.SampleType `json:"required"`
}

func (in orderRequest) header() sampling.Order {
	return sampling.Order{
		Buyer: in.Buyer, BuyingHouse: in.BuyingHouse, PO: in.PO, Style: in.Style,
		StyleName: in.StyleName, Season: in.Season, Pieces: in.Pieces,
		ShipOn: in.ShipOn, Required: in.Required,
	}
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var in orderRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var created sampling.Order
	if err := s.store.Write(func(register *sampling.Register) error {
		order, err := register.CreateOrder(in.header())
		created = order
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateOrder(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("order"))
	var in orderRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved sampling.Order
	if err := s.store.Write(func(register *sampling.Register) error {
		order, err := register.UpdateOrder(id, in.header())
		saved = order
		return err
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteOrder(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("order"))
	if err := s.store.Write(func(register *sampling.Register) error {
		return register.DeleteOrder(id)
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

type appendResponse struct {
	Entry sampling.Event      `json:"entry"`
	Board sampling.OrderBoard `json:"board"`
}

func (s *Server) handleAppend(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("order"))
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var in sampling.EventInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out appendResponse
	if err := s.store.Write(func(register *sampling.Register) error {
		entry, err := register.Append(id, in, register.Author)
		if err != nil {
			return err
		}
		out.Entry = entry
		order, _ := register.Find(id)
		out.Board = order.Board(asOf)
		return nil
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

type settingsRequest struct {
	Author string `json:"author"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *sampling.Register) error {
		register.Author = strings.TrimSpace(in.Author)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to read the board back as it stood on
// an earlier date — which is the question a claim asks.
func asOfParam(r *http.Request) (sampling.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return sampling.Today(), nil
	}
	parsed, err := sampling.ParseDate(raw)
	if err != nil {
		return sampling.Date{}, err
	}
	if parsed.Zero() {
		return sampling.Today(), nil
	}
	return parsed, nil
}

// statusFor keeps "no such order" a 404 and every refused entry a 400. The
// domain's messages are written to be read by the person at the keyboard, so
// they are passed through as they are.
func statusFor(err error) int {
	if strings.Contains(err.Error(), "there is no order") {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
