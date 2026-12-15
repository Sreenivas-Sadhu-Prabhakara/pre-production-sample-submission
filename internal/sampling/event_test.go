package sampling

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// chainFixture builds a register with a few entries on it.
func chainFixture(t *testing.T) *Order {
	t.Helper()
	_, order := fixture(t, TypeFit, TypePP)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")
	add(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-12"),
		Reference: "buyer mail 12 Jun", Note: "collar point long"})
	submitted(t, order, TypeFit, 2, "2026-06-16", "2026-06-17", "2026-06-20")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 2, On: MustParseDate("2026-06-24"),
		Verdict: VerdictApproved, Seal: SealGreen, Reference: "buyer mail 24 Jun"})
	return order
}

// TestChainVerifies — the ordinary case.
func TestChainVerifies(t *testing.T) {
	order := chainFixture(t)
	result := order.Verify()
	if !result.Intact {
		t.Fatalf("a register nobody touched must verify: %+v", result.Break)
	}
	if result.Events != len(order.Events) {
		t.Fatalf("the verify should walk every entry: %d of %d", result.Events, len(order.Events))
	}
	if result.Tag != "sample-event-v1" {
		t.Fatalf("the canonical form has to be tagged so a later field does not break old chains: %q", result.Tag)
	}
	for i, e := range order.Events {
		if e.Seq != i+1 || e.ID == "" || e.Hash == "" {
			t.Fatalf("entry %d is not properly chained: %+v", i, e)
		}
		if i > 0 && e.PrevHash != order.Events[i-1].Hash {
			t.Fatalf("entry %d does not follow the one before it", i)
		}
	}
	if !strings.Contains(order.Events[0].Canonical(), CanonicalVersion) {
		t.Fatalf("the version tag must be inside the hashed bytes, not beside them")
	}
}

// TestChainBreaksOnAnEditedEntry — the claim this tool makes is that editing
// the file by hand is detected and located. It is proved by editing the file.
func TestChainBreaksOnAnEditedEntry(t *testing.T) {
	order := chainFixture(t)

	raw, err := json.Marshal(order)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	// Somebody rewrites a buyer comment in the data file to read better in a
	// claim. The content changes; the stored hash does not.
	tampered := strings.Replace(string(raw), "collar point long", "collar point SHORT", 1)
	if tampered == string(raw) {
		t.Fatalf("the test did not find the text it meant to change")
	}
	var reloaded Order
	if err := json.Unmarshal([]byte(tampered), &reloaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	result := reloaded.Verify()
	if result.Intact {
		t.Fatalf("an edited entry must not verify")
	}
	if result.Break == nil {
		t.Fatalf("a broken chain has to name where it broke")
	}
	if result.Break.Seq != 4 || result.Break.EventID != "e4" {
		t.Fatalf("the break is at the comment, entry 4: %+v", result.Break)
	}
	if !strings.Contains(result.Break.Reason, "does not match its hash") {
		t.Fatalf("the reason should say the content and the hash disagree: %q", result.Break.Reason)
	}

	// A deleted entry is caught too, as a break in the links.
	short := Order{ID: order.ID, Events: append([]Event{}, order.Events...)}
	short.Events = append(short.Events[:3], short.Events[4:]...)
	gap := short.Verify()
	if gap.Intact || gap.Break == nil {
		t.Fatalf("removing an entry must break the chain")
	}
	if gap.Break.Seq != 4 {
		t.Fatalf("the break is where the removed entry was: %+v", gap.Break)
	}
}

// TestCanonicalFormCoversEveryField — a field left out of the canonical form
// could be changed without breaking the chain, which would make the claim
// false. Each field is flipped in turn and has to move the hash.
func TestCanonicalFormCoversEveryField(t *testing.T) {
	base := Event{
		ID: "e1", Seq: 1, Kind: KindDecision, RecordedAt: pinned, On: MustParseDate("2026-06-24"),
		Type: TypeFit, Version: 2, Party: PartyClosed, Courier: "DHL", AWB: "771001",
		Verdict: VerdictApproved, Seal: SealRed, StyleRev: 1, Reference: "buyer mail",
		Author: "merch", Note: "sealed", Supersedes: "e0",
	}
	original := chainHash("prev", base)

	changes := map[string]func(*Event){
		"id":         func(e *Event) { e.ID = "e2" },
		"seq":        func(e *Event) { e.Seq = 2 },
		"kind":       func(e *Event) { e.Kind = KindComment },
		"recordedAt": func(e *Event) { e.RecordedAt = pinned.Add(time.Hour) },
		"on":         func(e *Event) { e.On = MustParseDate("2026-06-25") },
		"type":       func(e *Event) { e.Type = TypePP },
		"version":    func(e *Event) { e.Version = 3 },
		"party":      func(e *Event) { e.Party = PartyBuyer },
		"courier":    func(e *Event) { e.Courier = "FedEx" },
		"awb":        func(e *Event) { e.AWB = "889002" },
		"verdict":    func(e *Event) { e.Verdict = VerdictRejected },
		"seal":       func(e *Event) { e.Seal = SealGreen },
		"styleRev":   func(e *Event) { e.StyleRev = 2 },
		"reference":  func(e *Event) { e.Reference = "other mail" },
		"author":     func(e *Event) { e.Author = "someone else" },
		"note":       func(e *Event) { e.Note = "not sealed" },
		"supersedes": func(e *Event) { e.Supersedes = "e9" },
	}
	for field, change := range changes {
		altered := base
		change(&altered)
		if chainHash("prev", altered) == original {
			t.Fatalf("changing %s did not change the hash — it is outside the canonical form", field)
		}
	}
	// And the previous hash is part of it, which is what makes it a chain.
	if chainHash("other", base) == original {
		t.Fatalf("the previous hash must feed into this entry's hash")
	}
	// A note cannot forge a field boundary.
	forged := base
	forged.Note = "sealed\tverdict=rejected"
	if strings.Count(forged.Canonical(), "\tverdict=") != 1 {
		t.Fatalf("a tab inside a value must not create a second field: %q", forged.Canonical())
	}
}

// TestParsersRefuseUnknownValues — trap 12's other half. Every vocabulary in
// this tool is parsed, never trusted.
func TestParsersRefuseUnknownValues(t *testing.T) {
	for _, raw := range []string{"", "  ", "muslin", "— choose —", "red seal sample "} {
		if _, err := ParseType(raw); err == nil && strings.TrimSpace(raw) != "red seal sample" {
			t.Fatalf("ParseType(%q) should have been refused", raw)
		}
	}
	if got, err := ParseType(" Red Seal "); err != nil || got != TypeRedSeal {
		t.Fatalf("a known spelling should parse: %q %v", got, err)
	}
	if got, err := ParseType("SIZE SET"); err != nil || got != TypeSizeSet {
		t.Fatalf("a known spelling should parse: %q %v", got, err)
	}
	if _, err := ParseParty("whoever"); err == nil {
		t.Fatalf("an unknown party should be refused")
	}
	if _, err := ParseKind("deleted"); err == nil {
		t.Fatalf("an unknown event kind should be refused")
	}
	if got, err := ParseSeal(""); err != nil || got != SealNone {
		t.Fatalf("silence means no seal, got %q %v", got, err)
	}
	if _, err := ParseSeal("RED"); err != nil {
		t.Fatalf("a seal should parse case-insensitively: %v", err)
	}
}

// TestDatesAreRealDays — a day that does not exist is refused rather than
// rolled into the next month.
func TestDatesAreRealDays(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "31-12-2026", "2026-13-01"} {
		if _, err := ParseDate(raw); err == nil {
			t.Fatalf("%q is not a date and should be refused", raw)
		}
	}
	if d, err := ParseDate(""); err != nil || !d.Zero() {
		t.Fatalf("an empty date is the zero date, not an error: %v", err)
	}
	if d, err := ParseDate("2028-02-29"); err != nil || d.String() != "2028-02-29" {
		t.Fatalf("a leap day is a real day: %v", err)
	}
	if got := DaysBetween(MustParseDate("2028-02-27"), MustParseDate("2028-03-01")); got != 3 {
		t.Fatalf("day counting must cross a leap February exactly: got %d", got)
	}
}
