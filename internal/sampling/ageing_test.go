package sampling

import (
	"strings"
	"testing"
)

func legDays(t *testing.T, a Ageing, party Party) int {
	t.Helper()
	for _, row := range a.ByParty {
		if row.Party == party {
			return row.Days
		}
	}
	return 0
}

// checkSplit asserts that the per-party days add up to the elapsed total. If
// they ever disagree, one side's delay has gone missing.
func checkSplit(t *testing.T, a Ageing) {
	t.Helper()
	sum := 0
	for _, row := range a.ByParty {
		sum += row.Days
	}
	if sum != a.TotalDays {
		t.Fatalf("the time on each side (%d) must account for the whole elapsed time (%d): %+v",
			sum, a.TotalDays, a.ByParty)
	}
}

// TestAgeingSubmittedAwaitingComment — the sample is with the buyer. The days
// since it was logged are ours plus the courier's plus theirs, and the board
// has to be able to show which is which.
func TestAgeingSubmittedAwaitingComment(t *testing.T) {
	_, order := fixture(t, TypeFit)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")

	a := order.TypeStatusOf(TypeFit, today()).Ageing
	if !a.Dated {
		t.Fatalf("this version is dated throughout: %q", a.Reason)
	}
	if a.With != PartyBuyer {
		t.Fatalf("the ball is in the buyer's court, got %q", a.With)
	}
	if a.TotalDays != 29 {
		t.Fatalf("elapsed since 1 June is 29 days, got %d", a.TotalDays)
	}
	if a.DaysInCourt != 23 {
		t.Fatalf("the buyer has had it since 7 June, 23 days, got %d", a.DaysInCourt)
	}
	if got := a.OursDays(); got != 2 {
		t.Fatalf("the sampling room held it for 2 days, got %d", got)
	}
	if got := a.TransitDays(); got != 4 {
		t.Fatalf("4 days with the courier, got %d", got)
	}
	if got := a.TheirsDays(); got != 23 {
		t.Fatalf("23 days with the buyer, got %d", got)
	}
	checkSplit(t, a)
}

// TestAgeingCommentReceivedAwaitingRevision — the comment moves the clock back
// to the sampling room. The buyer's five days stay on the buyer's side of the
// board, which is the whole point of splitting it.
func TestAgeingCommentReceivedAwaitingRevision(t *testing.T) {
	_, order := fixture(t, TypeFit)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")
	add(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-12"),
		Reference: "buyer mail 12 Jun", Note: "collar point 2mm long"})

	a := order.TypeStatusOf(TypeFit, today()).Ageing
	if a.With != PartyMaker {
		t.Fatalf("after a comment the ball is ours, got %q", a.With)
	}
	if a.DaysInCourt != 18 {
		t.Fatalf("we have held it since 12 June, 18 days, got %d", a.DaysInCourt)
	}
	if a.TotalDays != 29 {
		t.Fatalf("elapsed is still 29 days, got %d", a.TotalDays)
	}
	if got := a.TheirsDays(); got != 5 {
		t.Fatalf("the buyer had it for 5 days and keeps them, got %d", got)
	}
	if got := a.OursDays(); got != 20 {
		t.Fatalf("2 days before dispatch plus 18 since the comment is ours, got %d", got)
	}
	checkSplit(t, a)

	view := order.TypeStatusOf(TypeFit, today())
	if view.Status != StatusAwaitingUs {
		t.Fatalf("the stage is awaiting our revision, got %q", view.Status)
	}
	if !strings.Contains(view.Statement, "sampling room") {
		t.Fatalf("the statement must name whose court it is in: %q", view.Statement)
	}
}

// TestAgeingHandoverMidPeriod — a buying house takes delivery and sits on it
// for four days before the buyer's technical team ever sees it. Those four
// days are theirs, not ours.
func TestAgeingHandoverMidPeriod(t *testing.T) {
	_, order := fixture(t, TypePP)
	add(t, order, EventInput{Kind: KindLogged, Type: TypePP, Version: 1, On: MustParseDate("2026-06-01")})
	add(t, order, EventInput{Kind: KindDispatched, Type: TypePP, Version: 1, On: MustParseDate("2026-06-03"),
		Courier: "DHL", AWB: "771009"})
	add(t, order, EventInput{Kind: KindReceived, Type: TypePP, Version: 1, On: MustParseDate("2026-06-07"),
		Party: PartyBuyingHouse})
	add(t, order, EventInput{Kind: KindHandover, Type: TypePP, Version: 1, On: MustParseDate("2026-06-11"),
		Party: PartyBuyer, Note: "liaison office couriered it on to the buyer's tech team"})

	a := order.TypeStatusOf(TypePP, today()).Ageing
	if legDays(t, a, PartyBuyingHouse) != 4 {
		t.Fatalf("the buying house held it 7–11 June, 4 days, got %d", legDays(t, a, PartyBuyingHouse))
	}
	if legDays(t, a, PartyBuyer) != 19 {
		t.Fatalf("the buyer has had it since 11 June, 19 days, got %d", legDays(t, a, PartyBuyer))
	}
	if a.OursDays() != 2 {
		t.Fatalf("only the first 2 days are ours, got %d", a.OursDays())
	}
	if a.TheirsDays() != 23 {
		t.Fatalf("their side totals 23 days across the handover, got %d", a.TheirsDays())
	}
	if len(a.Legs) != 4 {
		t.Fatalf("four custody legs: maker, courier, buying house, buyer — got %d", len(a.Legs))
	}
	if !a.Legs[3].Open || a.Legs[3].Party != PartyBuyer {
		t.Fatalf("the open leg is the buyer's: %+v", a.Legs[3])
	}
	checkSplit(t, a)
}

// TestAgeingWithNoSubmitDate — trap 11. A version logged and never sent is not
// a sample at nought days; a version with no date at all cannot be aged, and
// the tool has to say so instead of printing a reassuring zero.
func TestAgeingWithNoSubmitDate(t *testing.T) {
	_, order := fixture(t, TypeTOP, TypeFit)

	// Logged, dated, never dispatched: the clock runs against us.
	add(t, order, EventInput{Kind: KindLogged, Type: TypeTOP, Version: 1, On: MustParseDate("2026-06-10")})
	view := order.TypeStatusOf(TypeTOP, today())
	if view.Status != StatusNotSubmitted || !view.Blocking {
		t.Fatalf("a logged, unsent sample is not submitted and blocks: %q", view.Status)
	}
	if view.Ageing.With != PartyMaker || view.Ageing.DaysInCourt != 20 {
		t.Fatalf("20 days in our own court since 10 June, got %q / %d", view.Ageing.With, view.Ageing.DaysInCourt)
	}
	if view.Latest.SubmittedOn.String() != "" {
		t.Fatalf("there is no submit date, so none should be reported")
	}

	// Logged with no date at all: refuse to invent an age.
	add(t, order, EventInput{Kind: KindLogged, Type: TypeFit, Version: 1})
	undated := order.TypeStatusOf(TypeFit, today())
	if undated.Ageing.Dated {
		t.Fatalf("a version with no dated entry cannot be aged")
	}
	if undated.Ageing.TotalDays != 0 || undated.Ageing.Reason == "" {
		t.Fatalf("an unageable version must carry its reason, not a bare nought: %+v", undated.Ageing)
	}
	if !strings.Contains(undated.Ageing.Reason, "not nought days") {
		t.Fatalf("the reason must say nought days is not the answer: %q", undated.Ageing.Reason)
	}
	if !strings.Contains(undated.Statement, "not nought days") {
		t.Fatalf("the board statement must carry the reason too: %q", undated.Statement)
	}

	board := order.Board(today())
	if board.Counts.Undated != 1 {
		t.Fatalf("the board should count the undated version, got %+v", board.Counts)
	}
	// A comment or decision cannot be filed against something never submitted.
	err := refuse(t, order, EventInput{Kind: KindDecision, Type: TypeTOP, Version: 1,
		On: MustParseDate("2026-06-20"), Verdict: VerdictApproved, Reference: "buyer mail"})
	if !strings.Contains(err.Error(), "has not been submitted") {
		t.Fatalf("the refusal should say the sample never went out: %v", err)
	}
}

// TestAgeingStopsOnApproval — a decided version stops accruing. Its elapsed
// time is the time it actually took, not the time since.
func TestAgeingStopsOnApproval(t *testing.T) {
	_, order := fixture(t, TypeFit)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")
	add(t, order, EventInput{Kind: KindDecision, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-11"),
		Verdict: VerdictApproved, Reference: "buyer mail 11 Jun"})

	a := order.TypeStatusOf(TypeFit, today()).Ageing
	if !a.Closed {
		t.Fatalf("an approved version is closed")
	}
	if a.ClosedOn.String() != "2026-06-11" {
		t.Fatalf("closed on the decision date, got %s", a.ClosedOn)
	}
	if a.TotalDays != 10 {
		t.Fatalf("1 June to 11 June is 10 days and stops there, got %d", a.TotalDays)
	}
	if a.DaysInCourt != 0 {
		t.Fatalf("nobody is holding a decided sample, got %d days in court", a.DaysInCourt)
	}
	checkSplit(t, a)

	// A further comment is recorded but does not restart anybody's clock: the
	// answer to a comment on an approved sample is a new version.
	add(t, order, EventInput{Kind: KindComment, Type: TypeFit, Version: 1, On: MustParseDate("2026-06-20"),
		Reference: "buyer mail 20 Jun", Note: "for the next style, shorten the placket"})
	after := order.TypeStatusOf(TypeFit, today())
	if after.Status != StatusApproved || after.Ageing.TotalDays != 10 {
		t.Fatalf("a later comment must not reopen an approved version: %q / %d days",
			after.Status, after.Ageing.TotalDays)
	}
	if len(after.Latest.Comments) != 1 {
		t.Fatalf("the comment is still on the record: %+v", after.Latest.Comments)
	}
}

// TestAgeingAsOfBeforeTheSampleExisted — looking back at a date before the
// version was logged says so rather than reporting a fresh sample.
func TestAgeingAsOfBeforeTheSampleExisted(t *testing.T) {
	_, order := fixture(t, TypeFit)
	submitted(t, order, TypeFit, 1, "2026-06-01", "2026-06-03", "2026-06-07")

	a := order.AgeVersion(TypeFit, 1, MustParseDate("2026-05-20"))
	if a.TotalDays != 0 || a.Reason == "" {
		t.Fatalf("as of 20 May this version did not exist: %+v", a)
	}
	if !strings.Contains(a.Reason, "had not been logged yet") {
		t.Fatalf("the reason must say the version did not exist yet: %q", a.Reason)
	}
}
