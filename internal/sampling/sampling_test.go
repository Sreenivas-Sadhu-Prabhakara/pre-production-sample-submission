package sampling

import (
	"testing"
	"time"
)

// The clock is pinned for the whole package so that every asserted date in
// these tests is in the past and the future-date guard is exercised on purpose
// rather than by the calendar moving.
var pinned = time.Date(2026, time.June, 30, 9, 0, 0, 0, time.UTC)

func init() { now = func() time.Time { return pinned } }

func today() Date { return NewDate(2026, time.June, 30) }

// fixture builds an order with a known sample plan.
func fixture(t *testing.T, required ...SampleType) (*Register, *Order) {
	t.Helper()
	r := New()
	if len(required) == 0 {
		required = DefaultRequired()
	}
	created, err := r.CreateOrder(Order{
		Buyer: "Northwind Apparel", PO: "PO-4471", Style: "NW-2210",
		StyleName: "Ladies woven shirt", ShipOn: MustParseDate("2026-09-15"),
		Pieces: 6000, Required: required,
	})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	order, ok := r.Find(created.ID)
	if !ok {
		t.Fatalf("order %s not found after creation", created.ID)
	}
	return r, order
}

// add appends an entry and fails the test if it is refused.
func add(t *testing.T, o *Order, in EventInput) Event {
	t.Helper()
	e, err := o.append(in, "merch")
	if err != nil {
		t.Fatalf("append %s %s v%d: %v", in.Kind, in.Type, in.Version, err)
	}
	return e
}

// refuse appends an entry that must be refused.
func refuse(t *testing.T, o *Order, in EventInput) error {
	t.Helper()
	before := len(o.Events)
	e, err := o.append(in, "merch")
	if err == nil {
		t.Fatalf("append %s %s v%d was accepted as %s, and should not have been", in.Kind, in.Type, in.Version, e.ID)
	}
	if len(o.Events) != before {
		t.Fatalf("a refused entry still changed the register: %d entries, was %d", len(o.Events), before)
	}
	return err
}

// submitted logs a version, dispatches it and has the buyer receive it. It is
// the normal path and most tests start from it.
func submitted(t *testing.T, o *Order, sample SampleType, version int, logged, sent, received string) {
	t.Helper()
	add(t, o, EventInput{Kind: KindLogged, Type: sample, Version: version, On: MustParseDate(logged)})
	add(t, o, EventInput{Kind: KindDispatched, Type: sample, Version: version, On: MustParseDate(sent),
		Courier: "DHL", AWB: "77100" + string(rune('0'+version))})
	if received != "" {
		add(t, o, EventInput{Kind: KindReceived, Type: sample, Version: version, On: MustParseDate(received),
			Party: PartyBuyer})
	}
}
