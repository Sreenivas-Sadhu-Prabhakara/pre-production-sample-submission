package sampling

import "fmt"

// Leg is one stretch of time a sample version sat with one party.
type Leg struct {
	Party Party  `json:"party"`
	Label string `json:"label"`
	From  Date   `json:"from"`
	To    Date   `json:"to"`
	Days  int    `json:"days"`
	Open  bool   `json:"open"`
	Since string `json:"since"`
}

// PartyDays is the time one party held a version, totalled across its legs.
type PartyDays struct {
	Party Party  `json:"party"`
	Label string `json:"label"`
	Days  int    `json:"days"`
}

// Ageing answers two questions that an elapsed-days figure cannot: whose court
// the ball is in now, and how the elapsed time divides between the sides.
//
// A merchandiser is measured on the first and chased on the second. Twenty-two
// days elapsed is a crisis if nineteen of them were ours and a chase-up if
// nineteen of them were the buyer's, and a board that prints only the total
// lets whoever is slow hide inside it.
type Ageing struct {
	Dated       bool        `json:"dated"`
	Reason      string      `json:"reason,omitempty"`
	From        Date        `json:"from"`
	AsOf        Date        `json:"asOf"`
	TotalDays   int         `json:"totalDays"`
	With        Party       `json:"with"`
	WithLabel   string      `json:"withLabel"`
	WithSince   Date        `json:"withSince"`
	DaysInCourt int         `json:"daysInCourt"`
	Closed      bool        `json:"closed"`
	ClosedOn    Date        `json:"closedOn"`
	ByParty     []PartyDays `json:"byParty"`
	Legs        []Leg       `json:"legs"`
}

// OursDays is the time the sampling room held the sample — the part of the
// elapsed time this side has to answer for.
func (a Ageing) OursDays() int { return a.days(PartyMaker) }

// TheirsDays is the time the buyer or their buying house held it.
func (a Ageing) TheirsDays() int {
	return a.days(PartyBuyer) + a.days(PartyBuyingHouse) + a.days(PartyLab)
}

// TransitDays is the time nobody could act, because it was with a courier.
func (a Ageing) TransitDays() int { return a.days(PartyTransit) }

func (a Ageing) days(p Party) int {
	for _, row := range a.ByParty {
		if row.Party == p {
			return row.Days
		}
	}
	return 0
}

// AgeVersion replays one version's dated entries into custody legs.
//
// Entries are replayed in the order they were appended, which is the order of
// the register, and timed by the date the operator asserted for each. Two
// dispatches in a row — a parcel lost and remade — stay one courier leg rather
// than becoming two, so a resend does not double-count the days.
func (o *Order) AgeVersion(t SampleType, version int, asOf Date) Ageing {
	out := Ageing{AsOf: asOf, ByParty: []PartyDays{}, Legs: []Leg{}}

	dated := []Event{}
	undated := 0
	for _, e := range o.movingEntries(t, version) {
		if e.On.Zero() {
			undated++
			continue
		}
		dated = append(dated, e)
	}

	if len(dated) == 0 {
		out.Reason = fmt.Sprintf("%s v%d carries no dated entry, so its ageing cannot be worked out. "+
			"This is not nought days: it is a sample whose dates nobody recorded.", t.Label(), version)
		if undated > 0 {
			out.Reason += " Add the date it was logged or dispatched."
		}
		return out
	}

	out.Dated = true
	out.From = dated[0].On
	if out.From.After(asOf) {
		out.Reason = fmt.Sprintf("as of %s, %s v%d had not been logged yet — it was first recorded on %s",
			asOf, t.Label(), version, out.From)
	}

	type span struct {
		party Party
		from  Date
		since string
	}
	current := span{party: dated[0].Party, from: dated[0].On, since: dated[0].ID}
	if current.party == "" {
		current.party = PartyMaker
	}

	push := func(to Date, open bool) {
		if current.from.After(asOf) {
			return
		}
		end := to
		if open || end.After(asOf) {
			end = asOf
		}
		days := DaysBetween(current.from, end)
		if days < 0 {
			days = 0
		}
		leg := Leg{Party: current.party, Label: current.party.Label(), From: current.from,
			Days: days, Open: open, Since: current.since}
		if !open {
			leg.To = to
		}
		out.Legs = append(out.Legs, leg)
	}

	for _, e := range dated[1:] {
		party := e.Party
		if party == "" {
			party = current.party
		}
		if party == current.party {
			// Same hands; the leg simply continues.
			continue
		}
		push(e.On, false)
		current = span{party: party, from: e.On, since: e.ID}
	}

	if current.party == PartyClosed {
		out.Closed = true
		out.ClosedOn = current.from
		out.With = PartyClosed
		out.WithLabel = PartyClosed.Label()
		out.WithSince = current.from
		out.TotalDays = DaysBetween(out.From, current.from)
		if out.TotalDays < 0 {
			out.TotalDays = 0
		}
	} else {
		push(asOf, true)
		out.With = current.party
		out.WithLabel = current.party.Label()
		out.WithSince = current.from
		out.DaysInCourt = DaysBetween(current.from, asOf)
		if out.DaysInCourt < 0 {
			out.DaysInCourt = 0
		}
		out.TotalDays = DaysBetween(out.From, asOf)
		if out.TotalDays < 0 {
			out.TotalDays = 0
		}
	}

	totals := map[Party]int{}
	for _, leg := range out.Legs {
		totals[leg.Party] += leg.Days
	}
	for _, p := range AllParties() {
		if days, ok := totals[p]; ok && p != PartyClosed {
			out.ByParty = append(out.ByParty, PartyDays{Party: p, Label: p.Label(), Days: days})
		}
	}
	return out
}
