package sampling

import (
	"strings"
	"testing"
)

// approveEverything submits and approves every sample type on the plan, with
// green seals on the ones a buyer would normally green-seal. It deliberately
// records no red seal.
func approveEverything(t *testing.T, order *Order) {
	t.Helper()
	day := 1
	next := func() string {
		day++
		return MustParseDate("2026-03-01").addForTest(day)
	}
	for _, sample := range order.Required {
		logged, sent, received := next(), next(), next()
		submitted(t, order, sample, 1, logged, sent, received)
		add(t, order, EventInput{Kind: KindDecision, Type: sample, Version: 1, On: MustParseDate(next()),
			Verdict: VerdictApproved, Seal: SealGreen, Reference: "buyer mail for " + string(sample)})
	}
}

// addForTest is a small helper so the fixtures can walk dates forward.
func (d Date) addForTest(days int) string { return AddDays(d, days).String() }

// TestNoCombinationOfApprovalsImpliesARedSeal is the second defect that loses
// real money. Bulk cutting against an unapproved sample cannot be undone, so
// the gate must be the seal and only the seal.
func TestNoCombinationOfApprovalsImpliesARedSeal(t *testing.T) {
	_, order := fixture(t, TypeProto, TypeFit, TypeSizeSet, TypePP, TypeRedSeal, TypeTOP)
	approveEverything(t, order)

	// Every required sample approved, green seals throughout, including on the
	// stage literally called the red-seal sample.
	board := order.Board(today())
	if board.Counts.Blocking != 0 {
		t.Fatalf("precondition: every required sample should be approved, %d still blocking", board.Counts.Blocking)
	}
	if order.TypeStatusOf(TypeRedSeal, today()).Status != StatusApproved {
		t.Fatalf("precondition: the red-seal sample stage should read approved")
	}

	if board.Bulk.Released {
		t.Fatalf("bulk must NOT be released without an explicit red seal, whatever else is approved")
	}
	if len(board.Bulk.Blocking) == 0 {
		t.Fatalf("a board that does not release bulk must say what is blocking it")
	}
	if !strings.Contains(board.Bulk.Headline, "BULK IS NOT RELEASED") {
		t.Fatalf("the headline must say plainly that bulk is not released: %q", board.Bulk.Headline)
	}
	if !strings.Contains(board.Bulk.Blocking[0], "green seal") {
		t.Fatalf("the blocking reason should name the facts that are not a red seal: %q", board.Bulk.Blocking[0])
	}
	if board.Bulk.SealEvent != "" {
		t.Fatalf("no seal was recorded, so none should be cited")
	}

	// A red seal needs its source named, because it is the entry that releases
	// bulk cutting.
	refuse(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-06-01"),
		Verdict: VerdictApproved, Seal: SealRed, Note: "sealed"})
	// And a seal cannot ride on a rejection.
	refuse(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-06-01"),
		Verdict: VerdictRejected, Seal: SealRed, Reference: "buyer mail"})

	add(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-06-02"),
		Verdict: VerdictApproved, Seal: SealRed, Reference: "sealed sample card NW-2210 signed 2 Jun",
		Note: "red seal received with the counter-sample"})

	board = order.Board(today())
	if !board.Bulk.Released {
		t.Fatalf("an explicit red seal on the latest version releases bulk: %v", board.Bulk.Blocking)
	}
	if board.Bulk.SealType != TypePP || board.Bulk.SealVersion != 1 {
		t.Fatalf("the release must name the sealed version: %+v", board.Bulk)
	}
	for _, want := range []string{"2026-06-02", "sealed sample card", "NW-2210", "revision 1", "BULK IS RELEASED"} {
		if !strings.Contains(board.Bulk.Headline, want) {
			t.Fatalf("the release headline must name %q: %q", want, board.Bulk.Headline)
		}
	}
}

// TestRedSealDoesNotCarryToANewVersion — the seal was given on v2 and v3 has
// since been logged. Bulk is not released, and the board says why.
func TestRedSealDoesNotCarryToANewVersion(t *testing.T) {
	_, order := fixture(t, TypePP)

	submitted(t, order, TypePP, 1, "2026-04-01", "2026-04-02", "2026-04-06")
	add(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictRevise, Reference: "buyer mail 10 Apr", Note: "pocket bar-tack missing"})
	submitted(t, order, TypePP, 2, "2026-04-20", "2026-04-21", "2026-04-25")
	add(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 2, On: MustParseDate("2026-04-30"),
		Verdict: VerdictApproved, Seal: SealRed, Reference: "sealed card 30 Apr"})

	if !order.Board(today()).Bulk.Released {
		t.Fatalf("precondition: the seal on v2 should release bulk while v2 is the latest version")
	}

	// A comment comes in and v3 is made. The seal is still on v2.
	add(t, order, EventInput{Kind: KindComment, Type: TypePP, Version: 2, On: MustParseDate("2026-05-06"),
		Reference: "buyer mail 6 May", Note: "label placement to move to the side seam"})
	add(t, order, EventInput{Kind: KindLogged, Type: TypePP, Version: 3, On: MustParseDate("2026-05-09")})

	bulk := order.Board(today()).Bulk
	if bulk.Released {
		t.Fatalf("a seal on v2 must not release bulk once v3 exists")
	}
	if bulk.SealVersion != 2 {
		t.Fatalf("the board should still name where the seal actually is: %+v", bulk)
	}
	joined := strings.Join(bulk.Blocking, " ")
	for _, want := range []string{"v2", "v3", "2026-05-09", "does not carry forward"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the blocking reason must name %q: %q", want, joined)
		}
	}
}

// TestRedSealDoesNotSurviveAStyleRevision — the sealed sample is no longer the
// garment being cut.
func TestRedSealDoesNotSurviveAStyleRevision(t *testing.T) {
	_, order := fixture(t, TypePP)

	submitted(t, order, TypePP, 1, "2026-04-01", "2026-04-02", "2026-04-06")
	add(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictApproved, Seal: SealRed, Reference: "sealed card 10 Apr"})
	if !order.Board(today()).Bulk.Released {
		t.Fatalf("precondition: bulk should be released before the style changes")
	}

	add(t, order, EventInput{Kind: KindStyleRevised, On: MustParseDate("2026-04-18"),
		Note: "buyer changed the fabric from 60s poplin to 40s twill", Reference: "tech pack rev B"})

	bulk := order.Board(today()).Bulk
	if bulk.Released {
		t.Fatalf("a red seal given against revision 1 must not release bulk at revision 2")
	}
	joined := strings.Join(bulk.Blocking, " ")
	for _, want := range []string{"revision 1", "revision 2", "40s twill"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the blocking reason must name %q: %q", want, joined)
		}
	}
}

// TestBulkBoardListsWhatIsOutstanding — the release verdict is the seal, and
// the board still has to show the sample work that is open, so an order with a
// seal and three blocked stages cannot read as finished.
func TestBulkBoardListsWhatIsOutstanding(t *testing.T) {
	_, order := fixture(t, TypeFit, TypePP, TypeTOP)
	submitted(t, order, TypePP, 1, "2026-04-01", "2026-04-02", "2026-04-06")
	add(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictApproved, Seal: SealRed, Reference: "sealed card 10 Apr"})

	board := order.Board(today())
	if !board.Bulk.Released {
		t.Fatalf("the seal is live, so bulk is released: %v", board.Bulk.Blocking)
	}
	if len(board.Bulk.Outstanding) != 2 {
		t.Fatalf("the fit sample and the TOP sample are still outstanding, got %d: %v",
			len(board.Bulk.Outstanding), board.Bulk.Outstanding)
	}
	if len(board.Blockers) != 2 || board.Counts.Blocking != 2 {
		t.Fatalf("a released order with open stages still reports its blockers: %+v", board.Counts)
	}
}

// TestSealVocabularyIsRefusedWhenUnknown — trap 12's server-side half. A form
// that sends a seal or a verdict this tool does not know is refused rather
// than stored as whatever text came in.
func TestSealVocabularyIsRefusedWhenUnknown(t *testing.T) {
	_, order := fixture(t, TypePP)
	submitted(t, order, TypePP, 1, "2026-04-01", "2026-04-02", "2026-04-06")

	refuse(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictApproved, Seal: "— choose a seal —", Reference: "x"})
	refuse(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: "approve?", Reference: "x"})
	refuse(t, order, EventInput{Kind: KindLogged, Type: "— not allocated —", Version: 1, On: MustParseDate("2026-04-10")})

	// An empty seal is "no seal", which is the only safe reading of silence.
	e := add(t, order, EventInput{Kind: KindDecision, Type: TypePP, Version: 1, On: MustParseDate("2026-04-10"),
		Verdict: VerdictApproved, Reference: "buyer mail 10 Apr"})
	if e.Seal != SealNone {
		t.Fatalf("a decision that sent no seal must carry none, got %q", e.Seal)
	}
	if order.Board(today()).Bulk.Released {
		t.Fatalf("an approval with no seal does not release bulk")
	}
}
