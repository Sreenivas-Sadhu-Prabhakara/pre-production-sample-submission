package sampling

import (
	"strings"
	"testing"
)

// TestApprovalBindsToVersionNotType is the defect this tool exists to prevent.
//
// v2 of the fit sample was approved. A comment came in, v3 was made and sent.
// A board that says "fit sample: approved" would release work against a garment
// the buyer has not seen. The approval belongs to v2 and the type must read as
// awaiting the buyer on v3.
func TestApprovalBindsToVersionNotType(t *testing.T) {
	_, order := fixture(t)

	submitted(t, order, TypeFit, 1, "2026-04-01", "2026-04-02", "2026-04-05")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictRevise, Reference: "buyer mail 10 Apr", Note: "sleeve length short by 1cm"})

	submitted(t, order, TypeFit, 2, "2026-04-14", "2026-04-15", "2026-04-18")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 2, On: MustParseDate("2026-04-22"),
		Verdict: VerdictApproved, Reference: "buyer mail 22 Apr"})

	// At this point, and only at this point, the type is approved.
	view := order.TypeStatusOf(TypeFit, today())
	if view.Status != StatusApproved {
		t.Fatalf("after v2 was approved the fit sample should read approved, got %q", view.Status)
	}
	if view.Latest == nil || view.Latest.Version != 2 {
		t.Fatalf("the status should come from v2")
	}

	// A comment arrives and v3 goes out.
	add(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 2, On: MustParseDate("2026-04-25"),
		Reference: "buyer mail 25 Apr", Note: "move the pocket 5mm"})
	submitted(t, order, TypeFit, 3, "2026-04-28", "2026-04-29", "2026-05-02")

	view = order.TypeStatusOf(TypeFit, today())
	if view.Status == StatusApproved || view.Status == StatusApprovedStaleStyle {
		t.Fatalf("the fit sample must NOT read as approved while v3 is in play: got %q", view.Status)
	}
	if view.Status != StatusAwaitingBuyer {
		t.Fatalf("the fit sample should be awaiting the buyer on v3, got %q", view.Status)
	}
	if !view.Blocking {
		t.Fatalf("a required sample awaiting the buyer blocks the order")
	}
	if view.Latest == nil || view.Latest.Version != 3 {
		t.Fatalf("the status must be derived from the highest version, v3")
	}

	// The approval is still on the record, against v2 and named as superseded.
	if len(view.ApprovedVersions) != 1 || view.ApprovedVersions[0] != 2 {
		t.Fatalf("v2's approval should still be on the record: %v", view.ApprovedVersions)
	}
	if !strings.Contains(view.Statement, "v2") || !strings.Contains(view.Statement, "superseded") {
		t.Fatalf("the statement must say the earlier approval is superseded, got %q", view.Statement)
	}
	// Trap 10: the status names the version, the party and the date it came from.
	for _, want := range []string{"v3", "buyer", "2026-05-02"} {
		if !strings.Contains(view.Statement, want) {
			t.Fatalf("the statement should name %q: %q", want, view.Statement)
		}
	}

	v2 := view.Versions[1]
	if !v2.Approved() || !v2.Superseded || v2.SupersededBy != 3 {
		t.Fatalf("v2 should read approved and superseded by v3: %+v", v2)
	}
}

// TestNotLoggedIsNotNotRequired keeps the three states a board confuses apart.
// An empty row for a required sample is a blocker; an empty row for a sample
// nobody asked for is nothing; a waived one is cleared with a reason.
func TestNotLoggedIsNotNotRequired(t *testing.T) {
	_, order := fixture(t, TypeProto, TypeFit, TypePP)

	required := order.TypeStatusOf(TypeFit, today())
	if required.Status != StatusNotLogged {
		t.Fatalf("a required sample with nothing logged should read not-logged, got %q", required.Status)
	}
	if !required.Blocking {
		t.Fatalf("a required sample with nothing logged must block")
	}
	if !strings.Contains(required.Statement, "not because nothing is needed") {
		t.Fatalf("the empty-row statement must say why it is empty: %q", required.Statement)
	}

	notAsked := order.TypeStatusOf(TypeSMS, today())
	if notAsked.Status != StatusNotRequired {
		t.Fatalf("a sample nobody asked for should read not-required, got %q", notAsked.Status)
	}
	if notAsked.Blocking {
		t.Fatalf("a sample nobody asked for does not block")
	}
	if required.Status == notAsked.Status {
		t.Fatalf("not-logged and not-required must be different statuses")
	}

	// Waiving needs a reason, and a waived stage reads cleared with that reason.
	refuse(t, order, EventInput{Kind: KindWaived, Type: TypeProto, On: MustParseDate("2026-03-01")})
	add(t, order, EventInput{Kind: KindWaived, Type: TypeProto, On: MustParseDate("2026-03-01"),
		Note:      "buyer carried the proto over from last season's NW-2108",
		Reference: "buyer mail 1 Mar"})
	waived := order.TypeStatusOf(TypeProto, today())
	if waived.Status != StatusWaived || waived.Blocking {
		t.Fatalf("a waived stage should be cleared, got %q blocking=%v", waived.Status, waived.Blocking)
	}
	if !strings.Contains(waived.Statement, "last season") {
		t.Fatalf("a waiver must carry its reason into the board: %q", waived.Statement)
	}

	// And the board keeps the blocker visible with a reason of its own.
	board := order.Board(today())
	if board.Counts.NotLogged != 2 {
		t.Fatalf("fit and PP are both required with nothing logged: %+v", board.Counts)
	}
	if len(board.Blockers) != 2 {
		t.Fatalf("expected two blockers, got %d", len(board.Blockers))
	}
	if board.Blockers[0].Dated {
		t.Fatalf("a never-logged sample has no clock; it must not report one as dated")
	}
	if !strings.Contains(board.Blockers[0].Reason, "no clock on it at all") {
		t.Fatalf("the never-logged blocker needs its reason: %q", board.Blockers[0].Reason)
	}
}

// TestRejectedThenResubmitted walks a rejection and the version that answers it.
func TestRejectedThenResubmitted(t *testing.T) {
	_, order := fixture(t, TypeSizeSet)

	submitted(t, order, TypeSizeSet, 1, "2026-05-01", "2026-05-02", "2026-05-06")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeSizeSet, Version: 1, On: MustParseDate("2026-05-11"),
		Verdict: VerdictRejected, Reference: "buyer mail 11 May", Note: "grading wrong across XL and XXL"})

	view := order.TypeStatusOf(TypeSizeSet, today())
	if view.Status != StatusRejected || !view.Blocking {
		t.Fatalf("a rejected latest version blocks: %q", view.Status)
	}
	if view.Ageing.With != PartyMaker {
		t.Fatalf("after a rejection the ball is in the sampling room's court, got %q", view.Ageing.With)
	}

	submitted(t, order, TypeSizeSet, 2, "2026-05-20", "2026-05-21", "2026-05-25")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeSizeSet, Version: 2, On: MustParseDate("2026-05-29"),
		Verdict: VerdictApprovedWithComments, Reference: "buyer mail 29 May", Note: "approved, hold the XXL waist at +1cm"})

	view = order.TypeStatusOf(TypeSizeSet, today())
	if view.Status != StatusApproved {
		t.Fatalf("the size set should read approved on v2, got %q", view.Status)
	}
	if view.Blocking {
		t.Fatalf("an approved required sample does not block")
	}
	if len(view.Versions) != 2 || view.Versions[0].State != StateRejected {
		t.Fatalf("v1's rejection must stay on the record")
	}
}

// TestTwoAWBsForOneVersion: a parcel goes missing and a second one goes out.
// That is two submissions of one version, not two versions, and the days are
// not counted twice.
func TestTwoAWBsForOneVersion(t *testing.T) {
	_, order := fixture(t, TypePP)

	add(t, order, EventInput{Kind: KindLogged, Type: TypePP, Version: 1, On: MustParseDate("2026-05-01")})
	add(t, order, EventInput{Kind: KindDispatched, Type: TypePP, Version: 1, On: MustParseDate("2026-05-02"),
		Courier: "DHL", AWB: "771001", Note: "parcel never scanned after Leipzig"})
	add(t, order, EventInput{Kind: KindDispatched, Type: TypePP, Version: 1, On: MustParseDate("2026-05-12"),
		Courier: "FedEx", AWB: "889002", Note: "remade and resent, same v1 spec"})
	add(t, order, EventInput{Kind: KindReceived, Type: TypePP, Version: 1, On: MustParseDate("2026-05-16"),
		Party: PartyBuyer})

	view := order.TypeStatusOf(TypePP, today())
	if order.HighestVersion(TypePP) != 1 {
		t.Fatalf("two AWBs must not become two versions: highest is v%d", order.HighestVersion(TypePP))
	}
	if len(view.Latest.Submissions) != 2 {
		t.Fatalf("both AWBs should be on the version, got %d", len(view.Latest.Submissions))
	}
	if view.Latest.Submissions[0].AWB != "771001" || view.Latest.Submissions[1].AWB != "889002" {
		t.Fatalf("both AWBs should be readable: %+v", view.Latest.Submissions)
	}
	if view.Latest.SubmittedOn.String() != "2026-05-02" {
		t.Fatalf("submitted-on is the first dispatch, got %s", view.Latest.SubmittedOn)
	}
	// The receipt attaches to the parcel that actually arrived.
	if view.Latest.Submissions[1].ReceivedOn.String() != "2026-05-16" {
		t.Fatalf("the receipt belongs to the second parcel: %+v", view.Latest.Submissions[1])
	}
	if !view.Latest.Submissions[0].ReceivedOn.Zero() {
		t.Fatalf("the lost parcel was never received and must not show a receipt date")
	}
	// Two dispatches in a row are one courier leg: 2 May to 16 May is 14 days
	// with the courier, not 14 plus 4.
	if got := view.Ageing.TransitDays(); got != 14 {
		t.Fatalf("a resend must not double-count the courier days: got %d, want 14", got)
	}
	if got := view.Ageing.TotalDays; got != DaysBetween(MustParseDate("2026-05-01"), today()) {
		t.Fatalf("total elapsed runs from the log date: got %d", got)
	}
}

// TestStyleChangedMidSampling: an approval given against an earlier garment
// does not quietly carry over to the new one.
func TestStyleChangedMidSampling(t *testing.T) {
	r, order := fixture(t, TypeFit, TypePP)

	submitted(t, order, TypeFit, 1, "2026-04-01", "2026-04-02", "2026-04-05")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 1, On: MustParseDate("2026-04-09"),
		Verdict: VerdictApproved, Reference: "buyer mail 9 Apr"})
	if got := order.TypeStatusOf(TypeFit, today()).Status; got != StatusApproved {
		t.Fatalf("precondition: fit should be approved, got %q", got)
	}

	// The header edit is refused: a style change is an entry, not a correction.
	if _, err := r.UpdateOrder(order.ID, Order{Buyer: order.Buyer, Style: "NW-2210-B"}); err == nil {
		t.Fatalf("changing the style through the header must be refused")
	}

	add(t, order, EventInput{Kind: KindStyleRevised, On: MustParseDate("2026-05-04"),
		Note:      "buyer moved to a two-button placket and changed the collar interlining",
		Reference: "tech pack rev B"})

	if order.StyleRev() != 2 {
		t.Fatalf("the order should be at style revision 2, got %d", order.StyleRev())
	}
	view := order.TypeStatusOf(TypeFit, today())
	if view.Status != StatusApprovedStaleStyle {
		t.Fatalf("an approval against revision 1 must not read as plain approved after revision 2: got %q", view.Status)
	}
	if !view.Blocking {
		t.Fatalf("an approval stranded on an earlier style still blocks the order")
	}
	if !strings.Contains(view.Statement, "revision 1") || !strings.Contains(view.Statement, "revision 2") {
		t.Fatalf("the statement must name both revisions: %q", view.Statement)
	}

	// A version logged after the revision is stamped with the new one.
	add(t, order, EventInput{Kind: KindLogged, Type: TypeFit, Version: 2, On: MustParseDate("2026-05-10")})
	fresh := order.TypeStatusOf(TypeFit, today())
	if fresh.Latest.StyleRev != 2 || fresh.Latest.StyleStale {
		t.Fatalf("v2 was made against revision 2 and is not stale: %+v", fresh.Latest)
	}
}

// TestRequiredTypeCannotBeQuietlyDropped — removing a required stage from the
// plan would make a blocker vanish, so it has to be a waiver with a reason.
func TestRequiredTypeCannotBeQuietlyDropped(t *testing.T) {
	r, order := fixture(t, TypeProto, TypeFit, TypePP)

	_, err := r.UpdateOrder(order.ID, Order{Buyer: order.Buyer, Required: []SampleType{TypeProto, TypeFit}})
	if err == nil {
		t.Fatalf("dropping a required sample type from the plan must be refused")
	}
	if !strings.Contains(err.Error(), "waiving it with a reason") {
		t.Fatalf("the refusal should point at the waiver: %v", err)
	}

	// Adding one is fine.
	if _, err := r.UpdateOrder(order.ID, Order{Buyer: order.Buyer,
		Required: []SampleType{TypeProto, TypeFit, TypePP, TypeTOP}}); err != nil {
		t.Fatalf("adding a required sample type should be allowed: %v", err)
	}
	if !order.Requires(TypeTOP) {
		t.Fatalf("TOP should now be required")
	}
}
