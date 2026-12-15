package sampling

import (
	"fmt"
	"sort"
	"strings"
)

// BulkRelease answers the only question that can lose real money: may the
// cutting room lay the bulk fabric?
//
// It is released by one thing and one thing only — an explicit red seal
// recorded against a specific sample version, still the latest version of that
// sample, taken against the style revision the order is at now. No number of
// approvals adds up to a red seal. A green seal is not a red seal. A sample
// type called "red-seal sample" being approved is not a red seal either: the
// seal is a decision somebody made, not a stage somebody passed.
type BulkRelease struct {
	Released bool `json:"released"`
	// Headline is the whole verdict in one sentence, for a list. Basis is the
	// same reason without the verdict in front of it, for a panel that already
	// shows the verdict in large type.
	Headline string `json:"headline"`
	Basis    string `json:"basis"`

	SealType      SampleType `json:"sealType,omitempty"`
	SealTypeLabel string     `json:"sealTypeLabel,omitempty"`
	SealVersion   int        `json:"sealVersion,omitempty"`
	SealedOn      Date       `json:"sealedOn"`
	SealReference string     `json:"sealReference,omitempty"`
	SealEvent     string     `json:"sealEvent,omitempty"`
	SealStyleRev  int        `json:"sealStyleRev,omitempty"`
	SealAuthor    string     `json:"sealAuthor,omitempty"`

	// Blocking is why bulk is not released, in plain sentences. It is never
	// empty when Released is false.
	Blocking []string `json:"blocking"`
	// Outstanding is the required sample work still open. It does not by
	// itself block bulk — the seal does — but it is what a merchandiser has
	// to clear, and it is listed so the board cannot read as finished.
	Outstanding []string `json:"outstanding"`
}

// BulkReleased is the gate. Called with the day being asked about.
func (o *Order) BulkReleased(asOf Date) BulkRelease {
	out := BulkRelease{Blocking: []string{}, Outstanding: []string{}}
	currentRev := o.StyleRev()

	// Find the most recent live red seal on the register.
	var seal *Event
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindDecision && e.Seal == SealRed {
			found := e
			seal = &found
		}
	}

	for _, t := range AllTypes() {
		view := o.TypeStatusOf(t, asOf)
		if view.Blocking {
			out.Outstanding = append(out.Outstanding, view.Statement)
		}
	}

	if seal == nil {
		out.Blocking = append(out.Blocking,
			"No red seal has been recorded on this order. Nothing else releases bulk: an approved fit sample, an approved PP sample, a green seal and a logged red-seal sample are all different facts from the seal itself.")
		out.Basis = "No red seal on this order."
		out.Headline = "BULK IS NOT RELEASED — " + out.Basis
		return out
	}

	out.SealType = seal.Type
	out.SealTypeLabel = seal.Type.Label()
	out.SealVersion = seal.Version
	out.SealedOn = seal.On
	out.SealReference = seal.Reference
	out.SealEvent = seal.ID
	out.SealAuthor = seal.Author
	out.SealStyleRev = o.versionStyleRev(seal.Type, seal.Version)

	highest := o.HighestVersion(seal.Type)
	if seal.Version < highest {
		loggedOn := o.versionLoggedOn(seal.Type, highest)
		out.Blocking = append(out.Blocking, fmt.Sprintf(
			"The red seal is on %s v%d, sealed %s, but v%d has since been logged%s. A seal belongs to the sample version it was given on; it does not carry forward to a sample the buyer has not seen.",
			seal.Type.Label(), seal.Version, seal.On, highest, loggedOnPhrase(loggedOn)))
	}
	if out.SealStyleRev > 0 && out.SealStyleRev < currentRev {
		out.Blocking = append(out.Blocking, fmt.Sprintf(
			"The red seal was given against style revision %d. The order is now at revision %d%s, so the sealed sample is not the garment being cut.",
			out.SealStyleRev, currentRev, o.lastStyleRevisionPhrase()))
	}

	if len(out.Blocking) == 0 {
		out.Released = true
		out.Basis = fmt.Sprintf(
			"Released by the red seal on %s v%d, sealed %s%s, recorded in entry %s. This releases bulk for style %s at revision %d and for nothing else.",
			seal.Type.Label(), seal.Version, seal.On, referencePhrase(seal.Reference), seal.ID, o.Style, currentRev)
		out.Headline = "BULK IS RELEASED — " + out.Basis
		return out
	}
	out.Basis = "The red seal on this order does not cover the sample now in play."
	out.Headline = "BULK IS NOT RELEASED — " + out.Basis
	return out
}

func loggedOnPhrase(on Date) string {
	if on.Zero() {
		return " (with no date recorded)"
	}
	return " on " + on.String()
}

func referencePhrase(reference string) string {
	if reference == "" {
		return ""
	}
	return " (" + reference + ")"
}

func (o *Order) lastStyleRevisionPhrase() string {
	revisions := o.StyleRevisions()
	if len(revisions) == 0 {
		return ""
	}
	last := revisions[len(revisions)-1]
	return fmt.Sprintf(" (revised %s: %s)", last.On, last.Note)
}

func (o *Order) versionStyleRev(t SampleType, version int) int {
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindLogged && e.Type == t && e.Version == version {
			if e.StyleRev == 0 {
				return 1
			}
			return e.StyleRev
		}
	}
	return 0
}

// versionLoggedOn is the date a version was booked in, zero if it was booked
// with no date.
func (o *Order) versionLoggedOn(t SampleType, version int) Date {
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindLogged && e.Type == t && e.Version == version {
			return e.On
		}
	}
	return Date{}
}

// ---------- the order board ----------

// Blocker is one thing standing between this order and bulk, with whose court
// it is in and how long it has been there.
type Blocker struct {
	Type      SampleType `json:"type"`
	Label     string     `json:"label"`
	Status    TypeStatus `json:"status"`
	Statement string     `json:"statement"`
	Party     Party      `json:"party"`
	PartyLab  string     `json:"partyLabel"`
	Holding   string     `json:"holding"`
	Since     Date       `json:"since"`
	Days      int        `json:"days"`
	TotalDays int        `json:"totalDays"`
	Dated     bool       `json:"dated"`
	Reason    string     `json:"reason,omitempty"`
}

// Counts is the headline tally for a board.
type Counts struct {
	Required     int `json:"required"`
	Approved     int `json:"approved"`
	Waived       int `json:"waived"`
	NotLogged    int `json:"notLogged"`
	WithBuyer    int `json:"withBuyer"`
	WithUs       int `json:"withUs"`
	InTransit    int `json:"inTransit"`
	Blocking     int `json:"blocking"`
	Undated      int `json:"undated"`
	DaysWithUs   int `json:"daysWithUs"`
	DaysWithThem int `json:"daysWithThem"`
	DaysTransit  int `json:"daysTransit"`
}

// OrderBoard is one order read whole: every sample type, the bulk gate, what is
// blocking, and whether the register still verifies.
type OrderBoard struct {
	Order       string     `json:"order"`
	Buyer       string     `json:"buyer"`
	BuyingHouse string     `json:"buyingHouse,omitempty"`
	PO          string     `json:"po,omitempty"`
	Style       string     `json:"style"`
	StyleName   string     `json:"styleName,omitempty"`
	StyleRev    int        `json:"styleRev"`
	Season      string     `json:"season,omitempty"`
	Pieces      int        `json:"pieces,omitempty"`
	ShipOn      Date       `json:"shipOn"`
	DaysToShip  int        `json:"daysToShip"`
	ShipKnown   bool       `json:"shipKnown"`
	AsOf        Date       `json:"asOf"`
	Types       []TypeView `json:"types"`

	Bulk     BulkRelease `json:"bulk"`
	Blockers []Blocker   `json:"blockers"`
	Counts   Counts      `json:"counts"`

	Chain     ChainResult `json:"chain"`
	Revisions []Event     `json:"revisions"`
}

// Board reads one order into the view a merchandiser works from.
func (o *Order) Board(asOf Date) OrderBoard {
	board := OrderBoard{
		Order: o.ID, Buyer: o.Buyer, BuyingHouse: o.BuyingHouse, PO: o.PO,
		Style: o.Style, StyleName: o.StyleName, StyleRev: o.StyleRev(),
		Season: o.Season, Pieces: o.Pieces, ShipOn: o.ShipOn, AsOf: asOf,
		Types: []TypeView{}, Blockers: []Blocker{},
		Chain: o.Verify(), Revisions: o.StyleRevisions(),
	}
	if !o.ShipOn.Zero() {
		board.ShipKnown = true
		board.DaysToShip = DaysBetween(asOf, o.ShipOn)
	}

	seen := map[SampleType]bool{}
	order := append(AllTypes(), o.Required...)
	for _, t := range order {
		if seen[t] {
			continue
		}
		seen[t] = true
		view := o.TypeStatusOf(t, asOf)
		if !view.Required && len(view.Versions) == 0 && view.Waiver == nil {
			continue // a stage nobody asked for and nobody logged
		}
		board.Types = append(board.Types, view)
	}
	sort.SliceStable(board.Types, func(i, j int) bool {
		return board.Types[i].Type.Rank() < board.Types[j].Type.Rank()
	})

	for _, view := range board.Types {
		if view.Required {
			board.Counts.Required++
		}
		switch view.Status {
		case StatusApproved:
			board.Counts.Approved++
		case StatusWaived:
			board.Counts.Waived++
		case StatusNotLogged:
			board.Counts.NotLogged++
		case StatusAwaitingBuyer:
			board.Counts.WithBuyer++
		case StatusAwaitingUs, StatusNotSubmitted, StatusRejected:
			board.Counts.WithUs++
		case StatusInTransit:
			board.Counts.InTransit++
		}
		board.Counts.DaysWithUs += view.Ageing.OursDays()
		board.Counts.DaysWithThem += view.Ageing.TheirsDays()
		board.Counts.DaysTransit += view.Ageing.TransitDays()
		if view.Latest != nil && !view.Latest.Ageing.Dated {
			board.Counts.Undated++
		}
		if !view.Blocking {
			continue
		}
		board.Counts.Blocking++
		blocker := Blocker{
			Type: view.Type, Label: view.Label, Status: view.Status, Statement: view.Statement,
			Dated: view.Ageing.Dated, Reason: view.Ageing.Reason,
		}
		if view.Latest != nil {
			blocker.Party = stateParty(view.Latest.State, view.Latest.Party)
			blocker.Since = view.Latest.Since
			blocker.Days = view.Ageing.DaysInCourt
			blocker.TotalDays = view.Ageing.TotalDays
		} else {
			blocker.Party = PartyMaker
			blocker.Dated = false
			blocker.Reason = "nothing has been logged for this required sample, so there is no clock on it at all"
		}
		blocker.PartyLab = blocker.Party.Label()
		blocker.Holding = blocker.Party.Holding()
		board.Blockers = append(board.Blockers, blocker)
	}

	// Worst first: nothing logged, then the longest wait, then the run order.
	sort.SliceStable(board.Blockers, func(i, j int) bool {
		a, b := board.Blockers[i], board.Blockers[j]
		if (a.Status == StatusNotLogged) != (b.Status == StatusNotLogged) {
			return a.Status == StatusNotLogged
		}
		if a.TotalDays != b.TotalDays {
			return a.TotalDays > b.TotalDays
		}
		return a.Type.Rank() < b.Type.Rank()
	})

	board.Bulk = o.BulkReleased(asOf)
	return board
}

// ---------- the register-wide board ----------

// OrderSummary is one line per order on the board that opens the tool.
type OrderSummary struct {
	Order       string      `json:"order"`
	Buyer       string      `json:"buyer"`
	PO          string      `json:"po,omitempty"`
	Style       string      `json:"style"`
	StyleRev    int         `json:"styleRev"`
	ShipOn      Date        `json:"shipOn"`
	ShipKnown   bool        `json:"shipKnown"`
	DaysToShip  int         `json:"daysToShip"`
	Released    bool        `json:"released"`
	BulkLine    string      `json:"bulkLine"`
	Blockers    int         `json:"blockers"`
	TopBlocker  string      `json:"topBlocker,omitempty"`
	WaitingWith Party       `json:"waitingWith,omitempty"`
	WaitingDays int         `json:"waitingDays"`
	Counts      Counts      `json:"counts"`
	ChainIntact bool        `json:"chainIntact"`
	Chain       ChainResult `json:"chain"`
}

// Summaries is the whole register, one line per order, the orders needing
// attention first.
func (r *Register) Summaries(asOf Date, buyer string) []OrderSummary {
	buyer = strings.TrimSpace(strings.ToLower(buyer))
	out := []OrderSummary{}
	for _, o := range r.Orders {
		if buyer != "" && strings.ToLower(o.Buyer) != buyer {
			continue
		}
		board := o.Board(asOf)
		row := OrderSummary{
			Order: o.ID, Buyer: o.Buyer, PO: o.PO, Style: o.Style, StyleRev: board.StyleRev,
			ShipOn: o.ShipOn, ShipKnown: board.ShipKnown, DaysToShip: board.DaysToShip,
			Released: board.Bulk.Released, BulkLine: board.Bulk.Headline,
			Blockers: len(board.Blockers), Counts: board.Counts,
			ChainIntact: board.Chain.Intact, Chain: board.Chain,
		}
		if len(board.Blockers) > 0 {
			top := board.Blockers[0]
			row.TopBlocker = top.Statement
			row.WaitingWith = top.Party
			row.WaitingDays = top.Days
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.ChainIntact != b.ChainIntact {
			return !a.ChainIntact
		}
		if (a.Blockers > 0) != (b.Blockers > 0) {
			return a.Blockers > 0
		}
		if a.ShipKnown != b.ShipKnown {
			return a.ShipKnown
		}
		if a.ShipKnown && a.DaysToShip != b.DaysToShip {
			return a.DaysToShip < b.DaysToShip
		}
		return a.Order < b.Order
	})
	return out
}

// ---------- the trail ----------

// TrailRow is one line of an order's register as a reader sees it: the entry
// itself, said in plain words, and whether a later correction replaced it.
type TrailRow struct {
	Event
	KindLabel    string `json:"kindLabel"`
	Line         string `json:"line"`
	Superseded   bool   `json:"superseded"`
	SupersededBy string `json:"supersededBy,omitempty"`
}

// Trail is the whole register of one order in the order it was written,
// corrections and all. A superseded entry is marked, never hidden: in a claim
// the fact that something was corrected, and when, is part of the evidence.
func (o *Order) Trail() []TrailRow {
	replaced := SupersededIDs(o.Events)
	out := make([]TrailRow, 0, len(o.Events))
	for _, e := range o.Events {
		row := TrailRow{Event: e, KindLabel: e.Kind.Label(), Line: describeEvent(e)}
		if by, ok := replaced[e.ID]; ok {
			row.Superseded = true
			row.SupersededBy = by
		}
		out = append(out, row)
	}
	return out
}

func describeEvent(e Event) string {
	var b strings.Builder
	if e.Type != "" {
		b.WriteString(e.Type.Label())
		if e.Version > 0 {
			fmt.Fprintf(&b, " v%d", e.Version)
		}
		b.WriteString(" — ")
	}
	switch e.Kind {
	case KindLogged:
		fmt.Fprintf(&b, "logged in the sampling room (style revision %d)", styleRevOr1(e.StyleRev))
	case KindDispatched:
		fmt.Fprintf(&b, "dispatched %s", describeCourier(e))
	case KindReceived:
		fmt.Fprintf(&b, "received by the %s", e.Party.Label())
	case KindHandover:
		fmt.Fprintf(&b, "handed to the %s", e.Party.Label())
	case KindComment:
		b.WriteString("buyer comment received")
	case KindDecision:
		b.WriteString(e.Verdict.Label())
		if e.Seal != SealNone {
			fmt.Fprintf(&b, ", %s", e.Seal.Label())
		}
	case KindWaived:
		b.WriteString("waived by agreement")
	case KindStyleRevised:
		fmt.Fprintf(&b, "style revised to revision %d", styleRevOr1(e.StyleRev))
	case KindNote:
		b.WriteString("note")
	}
	if e.Reference != "" {
		fmt.Fprintf(&b, " · %s", e.Reference)
	}
	if e.Note != "" {
		fmt.Fprintf(&b, " · %s", e.Note)
	}
	return b.String()
}

func styleRevOr1(rev int) int {
	if rev < 1 {
		return 1
	}
	return rev
}
