package sampling

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRecordingTimeIsSeparateFromTheAssertedDate — trap 4. The date the buyer's
// comment carries and the moment it was keyed in are two different facts, and a
// claim turns on the difference between them.
func TestRecordingTimeIsSeparateFromTheAssertedDate(t *testing.T) {
	_, order := fixture(t, TypeFit)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")

	// The comment is dated the 12th and keyed in on the 30th. Both stand.
	e := add(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-12"),
		Reference: "buyer mail 12 Jun 09:14", Note: "collar point long"})
	if e.On.String() != "2026-06-12" {
		t.Fatalf("the asserted date is the buyer's: %s", e.On)
	}
	if e.RecordedAt.Format("2006-01-02") != "2026-06-30" {
		t.Fatalf("the recording time is this tool's clock: %s", e.RecordedAt)
	}

	// Tomorrow has not happened.
	err := refuse(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-07-05"), Reference: "x", Note: "y"})
	if !strings.Contains(err.Error(), "in the future") {
		t.Fatalf("a future event date must be refused as such: %v", err)
	}

	// And a version's own history cannot run backwards.
	err = refuse(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-02"), Reference: "x", Note: "y"})
	if !strings.Contains(err.Error(), "out of order") {
		t.Fatalf("a comment dated before the dispatch it answers must be refused: %v", err)
	}
}

// TestCorrectionIsANewSupersedingEntry — trap 4. There is no edit path and no
// delete path. A wrong entry is corrected by a new one that names it, and both
// stay on the register.
func TestCorrectionIsANewSupersedingEntry(t *testing.T) {
	_, order := fixture(t, TypeFit)
	add(t, order, EventInput{Kind: KindLogged, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-01")})
	wrong := add(t, order, EventInput{Kind: KindDispatched, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-03"), Courier: "DHL", AWB: "771001"})

	// A correction needs a reason.
	refuse(t, order, EventInput{Kind: KindDispatched, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-03"), Courier: "DHL", AWB: "771999", Supersedes: wrong.ID})
	// And it has to name an entry that exists.
	refuse(t, order, EventInput{Kind: KindNote, On: MustParseDate("2026-06-03"),
		Note: "x", Supersedes: "e99"})

	right := add(t, order, EventInput{Kind: KindDispatched, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-03"), Courier: "DHL", AWB: "771999", Supersedes: wrong.ID,
		Note: "AWB was keyed from the wrong waybill — the parcel went on 771999"})

	if len(order.Events) != 3 {
		t.Fatalf("a correction adds an entry, it does not replace one: %d entries", len(order.Events))
	}
	if order.Events[1].AWB != "771001" {
		t.Fatalf("the superseded entry stays exactly as it was recorded")
	}
	superseded := SupersededIDs(order.Events)
	if superseded[wrong.ID] != right.ID {
		t.Fatalf("the trail must show which entry corrected which: %v", superseded)
	}

	// Derivation uses the correction and ignores what it replaced.
	view := order.TypeStatusOf(TypeFit, today())
	if len(view.Latest.Submissions) != 1 || view.Latest.Submissions[0].AWB != "771999" {
		t.Fatalf("the corrected AWB is the live one: %+v", view.Latest.Submissions)
	}

	// Correcting the same entry twice points at the wrong thing; the tool says
	// to correct the correction instead.
	err := refuse(t, order, EventInput{Kind: KindDispatched, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-03"), Courier: "FedEx", AWB: "880000", Supersedes: wrong.ID,
		Note: "another go"})
	if !strings.Contains(err.Error(), "already corrected") {
		t.Fatalf("a second correction of the same entry should be refused: %v", err)
	}
}

// TestCorrectingAnApprovalAway — a decision keyed against the wrong version is
// the exact mistake that strands an order. Correcting it must move the status
// with it.
func TestCorrectingAnApprovalAway(t *testing.T) {
	_, order := fixture(t, TypeFit)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")
	wrong := add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-11"), Verdict: VerdictApproved, Reference: "buyer mail 11 Jun"})
	if order.TypeStatusOf(TypeFit, today()).Status != StatusApproved {
		t.Fatalf("precondition: the fit sample reads approved")
	}

	add(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-11"),
		Reference: "buyer mail 11 Jun", Note: "the 11 Jun mail was a comment, not an approval",
		Supersedes: wrong.ID})

	view := order.TypeStatusOf(TypeFit, today())
	if view.Status == StatusApproved {
		t.Fatalf("the approval was corrected away and the status must follow")
	}
	if view.Status != StatusAwaitingUs {
		t.Fatalf("the stage is back to awaiting our revision, got %q", view.Status)
	}
	if len(view.ApprovedVersions) != 0 {
		t.Fatalf("no version carries a live approval now: %v", view.ApprovedVersions)
	}
	if len(order.Events) != 5 {
		t.Fatalf("the wrong approval is still on the register: %d entries", len(order.Events))
	}
}

// TestVersionsAreConsecutiveAndMustExist — the version number is what an
// approval hangs on, so a gap or a stray number is refused at the form.
func TestVersionsAreConsecutiveAndMustExist(t *testing.T) {
	_, order := fixture(t, TypeFit)

	err := refuse(t, order, EventInput{Kind: KindLogged, Type: TypeFit, Version: 3, On: MustParseDate("2026-06-01")})
	if !strings.Contains(err.Error(), "v1, not v3") {
		t.Fatalf("the next version is v1: %v", err)
	}
	err = refuse(t, order, EventInput{Kind: KindDispatched, Type: TypeFit, Version: 1,
		On: MustParseDate("2026-06-01"), Courier: "DHL", AWB: "1"})
	if !strings.Contains(err.Error(), "log the version before") {
		t.Fatalf("a dispatch against an unlogged version is refused: %v", err)
	}

	add(t, order, EventInput{Kind: KindLogged, Type: TypeFit, On: MustParseDate("2026-06-01")})
	if order.HighestVersion(TypeFit) != 1 {
		t.Fatalf("an omitted version number means the next one")
	}
	add(t, order, EventInput{Kind: KindLogged, Type: TypeFit, On: MustParseDate("2026-06-02")})
	if order.HighestVersion(TypeFit) != 2 {
		t.Fatalf("the second logged version is v2, got v%d", order.HighestVersion(TypeFit))
	}
	refuse(t, order, EventInput{Kind: KindLogged, Type: TypeFit, Version: 2, On: MustParseDate("2026-06-03")})
}

// TestWaiverRules — a waiver is recorded once, with a reason, and never twice.
func TestWaiverRules(t *testing.T) {
	_, order := fixture(t, TypeProto, TypeFit)

	refuse(t, order, EventInput{Kind: KindWaived, Type: TypeProto, On: MustParseDate("2026-03-01"),
		Reference: "buyer mail"})
	add(t, order, EventInput{Kind: KindWaived, Type: TypeProto, On: MustParseDate("2026-03-01"),
		Note: "carried over from NW-2108", Reference: "buyer mail 1 Mar"})
	err := refuse(t, order, EventInput{Kind: KindWaived, Type: TypeProto, On: MustParseDate("2026-03-05"),
		Note: "again"})
	if !strings.Contains(err.Error(), "already waived") {
		t.Fatalf("a second waiver on the same stage is refused: %v", err)
	}
}

// TestOrderHeaderAndDeletion — the header is a label and can be edited; an
// order with buyer correspondence against it cannot be deleted.
func TestOrderHeaderAndDeletion(t *testing.T) {
	r, order := fixture(t, TypeFit)

	if _, err := r.CreateOrder(Order{Buyer: "Northwind Apparel"}); err == nil {
		t.Fatalf("an order without a style reference must be refused")
	}
	if _, err := r.CreateOrder(Order{Style: "X-1"}); err == nil {
		t.Fatalf("an order without a buyer must be refused")
	}

	if _, err := r.UpdateOrder(order.ID, Order{Buyer: "Northwind Apparel Ltd", Season: "AW26"}); err != nil {
		t.Fatalf("editing the header labels is allowed: %v", err)
	}
	if order.Buyer != "Northwind Apparel Ltd" || order.Season != "AW26" {
		t.Fatalf("the header edit did not land: %+v", order)
	}

	spare, err := r.CreateOrder(Order{Buyer: "Northwind Apparel", Style: "NW-9999"})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if spare.ID == order.ID {
		t.Fatalf("two orders must not share an identifier")
	}
	if err := r.DeleteOrder(spare.ID); err != nil {
		t.Fatalf("an empty order opened by mistake can go: %v", err)
	}

	add(t, order, EventInput{Kind: KindLogged, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-01")})
	if err := r.DeleteOrder(order.ID); err == nil {
		t.Fatalf("an order with entries against it cannot be deleted")
	}
}

// TestRegisterRoundTrip — the file is the register. It has to come back the
// same, hashes included, or the verify operation would cry tamper on a reload.
func TestRegisterRoundTrip(t *testing.T) {
	r, order := fixture(t)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-11"),
		Verdict: VerdictApproved, Seal: SealGreen, Reference: "buyer mail 11 Jun"})

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	loaded := New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	loaded.Normalise()

	back, ok := loaded.Find(order.ID)
	if !ok {
		t.Fatalf("the order did not survive the round trip")
	}
	if result := back.Verify(); !result.Intact {
		t.Fatalf("the chain must still verify after a reload: %+v", result.Break)
	}
	if got := back.TypeStatusOf(TypeFit, today()).Statement; got != order.TypeStatusOf(TypeFit, today()).Statement {
		t.Fatalf("the board reads differently after a reload:\n %s\n %s", got, order.TypeStatusOf(TypeFit, today()).Statement)
	}
}

// TestSummariesPutTroubleFirst — the opening board is ordered by what needs
// attention, and every line says plainly whether bulk is released.
func TestSummariesPutTroubleFirst(t *testing.T) {
	r, first := fixture(t, TypePP)
	submitted(t, first, TypePP, 1, "2026-04-01", "2026-04-02", "2026-04-06")
	add(t, first, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictApproved, Seal: SealRed, Reference: "sealed card 10 Apr"})

	created, err := r.CreateOrder(Order{Buyer: "Harbour Mills", PO: "PO-9", Style: "HM-1",
		ShipOn: MustParseDate("2026-12-01"), Required: []SampleType{TypeFit}})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}

	rows := r.Summaries(today(), "")
	if len(rows) != 2 {
		t.Fatalf("two orders on the register, got %d", len(rows))
	}
	if rows[0].Order != created.ID {
		t.Fatalf("the order with a blocker sorts first, got %s", rows[0].Order)
	}
	if rows[0].Released || !strings.Contains(rows[0].BulkLine, "BULK IS NOT RELEASED") {
		t.Fatalf("an order with no seal says so on its own line: %q", rows[0].BulkLine)
	}
	if !rows[1].Released {
		t.Fatalf("the sealed order reads released")
	}
	if got := r.Summaries(today(), "Harbour Mills"); len(got) != 1 {
		t.Fatalf("filtering by buyer should give one row, got %d", len(got))
	}
	if got := r.Buyers(); len(got) != 2 {
		t.Fatalf("two buyers on the register, got %v", got)
	}
}
