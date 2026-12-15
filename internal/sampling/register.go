package sampling

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Register is everything this tool holds: the orders under sampling, and the
// name the sampling room signs entries with by default.
// Orders are held by pointer so that a pointer handed out by Find stays valid
// when another order is added. A slice of values would move underneath it, and
// an entry would be appended to a copy nobody can see.
type Register struct {
	Author string   `json:"author,omitempty"`
	Orders []*Order `json:"orders"`
}

// New starts an empty register.
func New() *Register { return &Register{Orders: []*Order{}} }

// Order is one buyer order or style under sampling. The header is a label: the
// buyer's name, the PO number, the ship date. The register of record is Events,
// which is append-only.
//
// Style is the one header field that changes what an approval means, so it does
// not move with an ordinary edit. It changes only through a style-revision
// entry, which is on the chain and which strands every approval taken against
// the older garment.
type Order struct {
	ID          string       `json:"id"`
	Buyer       string       `json:"buyer"`
	BuyingHouse string       `json:"buyingHouse,omitempty"`
	PO          string       `json:"po,omitempty"`
	Style       string       `json:"style"`
	StyleName   string       `json:"styleName,omitempty"`
	Season      string       `json:"season,omitempty"`
	Pieces      int          `json:"pieces,omitempty"`
	ShipOn      Date         `json:"shipOn"`
	Required    []SampleType `json:"required"`
	CreatedAt   time.Time    `json:"createdAt"`
	Events      []Event      `json:"events"`
}

// DefaultRequired is the sample run most buying houses ask a garment exporter
// for. It is this tool's starting point and nothing more: every buyer's own
// sampling manual wins, and the set is edited per order.
func DefaultRequired() []SampleType {
	return []SampleType{TypeProto, TypeFit, TypeSizeSet, TypePP, TypeRedSeal, TypeTOP}
}

// EventInput is what a caller may supply when appending. The fields this tool
// owns — the sequence, the recording time, the identifier, the style revision
// in force and the hashes — are not among them, so they cannot be dictated or
// back-dated from outside.
type EventInput struct {
	Kind       EventKind  `json:"kind"`
	On         Date       `json:"on"`
	Type       SampleType `json:"type,omitempty"`
	Version    int        `json:"version,omitempty"`
	Party      Party      `json:"party,omitempty"`
	Courier    string     `json:"courier,omitempty"`
	AWB        string     `json:"awb,omitempty"`
	Verdict    Verdict    `json:"verdict,omitempty"`
	Seal       Seal       `json:"seal,omitempty"`
	Reference  string     `json:"reference,omitempty"`
	Author     string     `json:"author,omitempty"`
	Note       string     `json:"note,omitempty"`
	Supersedes string     `json:"supersedes,omitempty"`
}

// ---------- orders ----------

// Normalise tidies a register loaded from disk: identifiers filled in, required
// sets in run order with no duplicates, orders sorted by ship date.
func (r *Register) Normalise() {
	if r.Orders == nil {
		r.Orders = []*Order{}
	}
	for _, o := range r.Orders {
		if o == nil {
			continue
		}
		o.ID = strings.TrimSpace(o.ID)
		if o.ID == "" {
			o.ID = r.freeID(orderID(o.Buyer, o.PO, o.Style))
		}
		o.Required = sortTypes(dedupeTypes(o.Required))
		if o.Events == nil {
			o.Events = []Event{}
		}
	}
	live := r.Orders[:0]
	for _, o := range r.Orders {
		if o != nil {
			live = append(live, o)
		}
	}
	r.Orders = live
	sort.SliceStable(r.Orders, func(i, j int) bool {
		a, b := r.Orders[i], r.Orders[j]
		switch {
		case a.ShipOn.Zero() != b.ShipOn.Zero():
			return b.ShipOn.Zero() // a dated order sorts before an undated one
		case !a.ShipOn.Equal(b.ShipOn):
			return a.ShipOn.Before(b.ShipOn)
		}
		return a.ID < b.ID
	})
}

// Find returns a pointer to an order so a caller can append to it. The pointer
// is only valid while the store's write lock is held.
func (r *Register) Find(id string) (*Order, bool) {
	id = strings.TrimSpace(id)
	for _, o := range r.Orders {
		if o != nil && o.ID == id {
			return o, true
		}
	}
	return nil, false
}

// Buyers lists the buyers on the register, for the interface's filters.
func (r *Register) Buyers() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, o := range r.Orders {
		name := strings.TrimSpace(o.Buyer)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// CreateOrder adds an order. An order needs a buyer and a style reference: an
// approval that cannot name the garment it was given against is worthless.
func (r *Register) CreateOrder(in Order) (Order, error) {
	in.Buyer = strings.TrimSpace(in.Buyer)
	in.Style = strings.TrimSpace(in.Style)
	in.PO = strings.TrimSpace(in.PO)
	if in.Buyer == "" {
		return Order{}, fmt.Errorf("an order needs the buyer's name")
	}
	if in.Style == "" {
		return Order{}, fmt.Errorf("an order needs a style reference — an approval has to name the garment it was given against")
	}
	if in.Pieces < 0 {
		return Order{}, fmt.Errorf("an order quantity cannot be negative")
	}
	required := sortTypes(dedupeTypes(in.Required))
	if len(required) == 0 {
		required = DefaultRequired()
	}
	for _, t := range required {
		if _, err := ParseType(string(t)); err != nil {
			return Order{}, err
		}
	}
	order := Order{
		ID:          r.freeID(orderID(in.Buyer, in.PO, in.Style)),
		Buyer:       in.Buyer,
		BuyingHouse: strings.TrimSpace(in.BuyingHouse),
		PO:          in.PO,
		Style:       in.Style,
		StyleName:   strings.TrimSpace(in.StyleName),
		Season:      strings.TrimSpace(in.Season),
		Pieces:      in.Pieces,
		ShipOn:      in.ShipOn,
		Required:    required,
		CreatedAt:   now(),
		Events:      []Event{},
	}
	stored := order
	r.Orders = append(r.Orders, &stored)
	r.Normalise()
	return order, nil
}

// UpdateOrder changes the header fields that are only labels, and refuses the
// two changes that would rewrite history: the style reference, which moves only
// through a style revision, and dropping a required sample type, which is a
// waiver with a reason and not a deletion.
func (r *Register) UpdateOrder(id string, in Order) (Order, error) {
	order, ok := r.Find(id)
	if !ok {
		return Order{}, fmt.Errorf("there is no order %q on this register", id)
	}
	if style := strings.TrimSpace(in.Style); style != "" && style != order.Style {
		return Order{}, fmt.Errorf("the style reference changes only through a style revision, so that approvals given against %q are not quietly carried over to %q", order.Style, style)
	}
	if strings.TrimSpace(in.Buyer) == "" {
		return Order{}, fmt.Errorf("an order needs the buyer's name")
	}
	if in.Pieces < 0 {
		return Order{}, fmt.Errorf("an order quantity cannot be negative")
	}
	wanted := dedupeTypes(in.Required)
	if len(wanted) > 0 {
		for _, t := range wanted {
			if _, err := ParseType(string(t)); err != nil {
				return Order{}, err
			}
		}
		have := map[SampleType]bool{}
		for _, t := range wanted {
			have[t] = true
		}
		for _, t := range order.Required {
			if !have[t] {
				return Order{}, fmt.Errorf("%s is already required on this order — drop it by waiving it with a reason, not by removing it from the list, so the board cannot read a dropped sample as one that was never needed", t.Label())
			}
		}
		order.Required = sortTypes(wanted)
	}
	order.Buyer = strings.TrimSpace(in.Buyer)
	order.BuyingHouse = strings.TrimSpace(in.BuyingHouse)
	order.PO = strings.TrimSpace(in.PO)
	order.StyleName = strings.TrimSpace(in.StyleName)
	order.Season = strings.TrimSpace(in.Season)
	order.Pieces = in.Pieces
	order.ShipOn = in.ShipOn
	out := *order
	r.Normalise()
	return out, nil
}

// DeleteOrder removes an order that was opened by mistake. It is refused once
// anything has been appended to it: at that point it is a register with buyer
// correspondence in it, and a register is not deleted.
func (r *Register) DeleteOrder(id string) error {
	for i := range r.Orders {
		if r.Orders[i].ID != strings.TrimSpace(id) {
			continue
		}
		if len(r.Orders[i].Events) > 0 {
			return fmt.Errorf("order %s has %d entries on its register — an order with submissions, comments or approvals against it cannot be deleted", id, len(r.Orders[i].Events))
		}
		r.Orders = append(r.Orders[:i], r.Orders[i+1:]...)
		return nil
	}
	return fmt.Errorf("there is no order %q on this register", id)
}

// ---------- the register of record ----------

// Append validates one fact and adds it to the order's chain. Nothing in this
// tool changes an entry that is already on a chain.
func (r *Register) Append(orderID string, in EventInput, author string) (Event, error) {
	order, ok := r.Find(orderID)
	if !ok {
		return Event{}, fmt.Errorf("there is no order %q on this register", orderID)
	}
	return order.append(in, author)
}

func (o *Order) append(in EventInput, author string) (Event, error) {
	kind, err := ParseKind(string(in.Kind))
	if err != nil {
		return Event{}, err
	}

	recordedAt := now()
	today := NewDate(recordedAt.Year(), recordedAt.Month(), recordedAt.Day())

	e := Event{
		Kind:       kind,
		RecordedAt: recordedAt,
		On:         in.On,
		Version:    in.Version,
		Courier:    strings.TrimSpace(in.Courier),
		AWB:        strings.TrimSpace(in.AWB),
		Reference:  strings.TrimSpace(in.Reference),
		Note:       strings.TrimSpace(in.Note),
		Supersedes: strings.TrimSpace(in.Supersedes),
		Author:     strings.TrimSpace(in.Author),
	}
	if e.Author == "" {
		e.Author = strings.TrimSpace(author)
	}

	// The date the operator asserts for the event may be earlier than today —
	// a comment that arrived on Friday is keyed in on Monday, and that gap is
	// visible because the two dates are stored separately. It may never be
	// later: nothing has happened tomorrow yet.
	if !e.On.Zero() && e.On.After(today) {
		return Event{}, fmt.Errorf("%s is in the future — an entry records something that has happened", e.On)
	}
	if e.On.Zero() && kind != KindLogged {
		return Event{}, fmt.Errorf("a %s entry needs the date it happened", kind.Label())
	}

	if e.Supersedes != "" {
		if err := o.checkSupersedes(e.Supersedes); err != nil {
			return Event{}, err
		}
		if e.Note == "" {
			return Event{}, fmt.Errorf("a correction needs a note saying what was wrong with the entry it supersedes")
		}
	}

	if kind.versioned() {
		sampleType, err := ParseType(string(in.Type))
		if err != nil {
			return Event{}, err
		}
		e.Type = sampleType
		if err := o.checkVersioned(&e); err != nil {
			return Event{}, err
		}
	} else if strings.TrimSpace(string(in.Type)) != "" {
		sampleType, err := ParseType(string(in.Type))
		if err != nil {
			return Event{}, err
		}
		e.Type = sampleType
		e.Version = 0
	}

	if err := o.checkKind(&e, in); err != nil {
		return Event{}, err
	}

	e.Seq = len(o.Events) + 1
	e.ID = "e" + strconv.Itoa(e.Seq)
	if len(o.Events) > 0 {
		e.PrevHash = o.Events[len(o.Events)-1].Hash
	}
	e.Hash = chainHash(e.PrevHash, e)
	o.Events = append(o.Events, e)
	return e, nil
}

func (o *Order) checkSupersedes(id string) error {
	found := false
	for _, e := range o.Events {
		if e.ID == id {
			found = true
		}
		if e.Supersedes == id {
			return fmt.Errorf("entry %s was already corrected by %s — correct %s instead", id, e.ID, e.ID)
		}
	}
	if !found {
		return fmt.Errorf("there is no entry %q on this order's register", id)
	}
	return nil
}

// checkVersioned settles which version an entry belongs to and refuses the two
// ways a version number goes wrong: logging a version out of turn, and filing
// a submission or a decision against a version nobody logged.
func (o *Order) checkVersioned(e *Event) error {
	highest := o.HighestVersion(e.Type)
	if e.Kind == KindLogged {
		if e.Version == 0 {
			e.Version = highest + 1
		}
		if e.Version != highest+1 {
			return fmt.Errorf("the next %s version is v%d, not v%d — versions are consecutive so that an approval can be read back against the right one", e.Type.Label(), highest+1, e.Version)
		}
		return nil
	}
	if e.Version == 0 {
		e.Version = highest
	}
	if e.Version < 1 || e.Version > highest {
		return fmt.Errorf("there is no %s v%d on this order — log the version before filing anything against it", e.Type.Label(), e.Version)
	}
	if !o.versionLogged(e.Type, e.Version) {
		return fmt.Errorf("%s v%d was logged and then that entry was corrected away — log it again before filing against it", e.Type.Label(), e.Version)
	}

	// Dates within one version only move forward. Without this a comment can
	// be dated before the dispatch it answers, and the ageing it feeds would
	// run backwards.
	if last, ok := o.lastDated(e.Type, e.Version); ok && !e.On.Zero() && e.On.Before(last.On) {
		return fmt.Errorf("%s v%d already has a %s dated %s — an entry dated %s would put this version's history out of order",
			e.Type.Label(), e.Version, last.Kind.Label(), last.On, e.On)
	}
	return nil
}

func (o *Order) checkKind(e *Event, in EventInput) error {
	party, err := ParseParty(string(in.Party))
	if strings.TrimSpace(string(in.Party)) != "" && err != nil {
		return err
	}

	switch e.Kind {
	case KindLogged:
		e.Party = PartyMaker
		e.StyleRev = o.StyleRev()

	case KindDispatched:
		if e.Courier == "" && e.AWB == "" {
			return fmt.Errorf("a dispatch needs the courier or the AWB — it is the proof the sample left")
		}
		e.Party = PartyTransit
		if party == PartyBuyer || party == PartyBuyingHouse || party == PartyLab {
			// Recorded as the destination; custody is still the courier's
			// until somebody confirms receipt.
			e.Note = appendNote(e.Note, "sent to the "+party.Label())
			e.Party = PartyTransit
		}

	case KindReceived:
		e.Party = PartyBuyer
		if party != "" {
			e.Party = party
		}
		if e.Party == PartyTransit || e.Party == PartyClosed {
			return fmt.Errorf("a receipt is confirmed by whoever took the sample, not by %q", e.Party)
		}

	case KindHandover:
		if party == "" {
			return fmt.Errorf("a handover needs the party the sample went to")
		}
		if party == PartyClosed {
			return fmt.Errorf("a handover needs a real party — use a decision to close a version")
		}
		e.Party = party

	case KindComment:
		if err := o.requireSubmitted(e); err != nil {
			return err
		}
		if e.Reference == "" && e.Note == "" {
			return fmt.Errorf("a buyer comment needs its reference or its substance — in a claim the comment is the evidence, and an empty one proves nothing")
		}
		// A comment puts the ball back in the sampling room's court.
		e.Party = PartyMaker

	case KindDecision:
		if err := o.requireSubmitted(e); err != nil {
			return err
		}
		verdict, err := ParseVerdict(string(in.Verdict))
		if err != nil {
			return err
		}
		e.Verdict = verdict
		seal, err := ParseSeal(string(in.Seal))
		if err != nil {
			return err
		}
		e.Seal = seal
		if e.Reference == "" && e.Note == "" {
			return fmt.Errorf("a decision needs its reference or its substance — it is the evidence that the buyer said this")
		}
		if seal == SealRed && e.Reference == "" {
			return fmt.Errorf("a red seal needs the reference it came on — the buyer's email, the seal card, the signed sample tag — because it is the entry that releases bulk cutting")
		}
		if seal != SealNone && !verdict.Approves() {
			return fmt.Errorf("a %s cannot sit on a %q decision", seal.Label(), verdict.Label())
		}
		if verdict.Approves() {
			e.Party = PartyClosed
		} else {
			e.Party = PartyMaker
		}

	case KindWaived:
		if e.Type == "" {
			return fmt.Errorf("a waiver names the sample type that was dropped")
		}
		e.Version = 0
		if e.Note == "" {
			return fmt.Errorf("a waiver needs the reason it was agreed — a sample dropped without a recorded reason is indistinguishable from one nobody did")
		}
		if waiver, ok := o.Waiver(e.Type); ok {
			return fmt.Errorf("%s was already waived on %s (entry %s)", e.Type.Label(), waiver.On, waiver.ID)
		}

	case KindStyleRevised:
		if e.Note == "" {
			return fmt.Errorf("a style revision needs a note saying what changed — it is what tells a reader why an approval no longer counts")
		}
		e.StyleRev = o.StyleRev() + 1

	case KindNote:
		if e.Note == "" {
			return fmt.Errorf("a note needs something in it")
		}
	}
	return nil
}

// requireSubmitted refuses a comment or a decision on a version that never left
// the sampling room. A buyer cannot have an opinion on a sample they have not
// been given, and an approval with no submission behind it breaks the ageing
// and misleads the board.
func (o *Order) requireSubmitted(e *Event) error {
	for _, live := range liveEvents(o.Events) {
		if live.Type != e.Type || live.Version != e.Version {
			continue
		}
		switch live.Kind {
		case KindDispatched, KindReceived:
			return nil
		case KindHandover:
			if live.Party != PartyMaker {
				return nil
			}
		}
	}
	return fmt.Errorf("%s v%d has not been submitted — record the dispatch or the handover before the %s that answers it",
		e.Type.Label(), e.Version, e.Kind.Label())
}

// ---------- reading a version back ----------

// HighestVersion is the largest version number logged for a sample type, or
// nought where none has been. A corrected-away log entry does not count.
func (o *Order) HighestVersion(t SampleType) int {
	highest := 0
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindLogged && e.Type == t && e.Version > highest {
			highest = e.Version
		}
	}
	return highest
}

func (o *Order) versionLogged(t SampleType, version int) bool {
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindLogged && e.Type == t && e.Version == version {
			return true
		}
	}
	return false
}

// lastDated is the most recent live dated entry for one version, in chain order.
func (o *Order) lastDated(t SampleType, version int) (Event, bool) {
	var out Event
	found := false
	for _, e := range liveEvents(o.Events) {
		if e.Type == t && e.Version == version && !e.On.Zero() {
			out, found = e, true
		}
	}
	return out, found
}

// StyleRev is the revision the garment is at now. It starts at 1 and steps on
// every live style revision.
func (o *Order) StyleRev() int {
	rev := 1
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindStyleRevised {
			rev++
		}
	}
	return rev
}

// StyleRevisions is the history of style changes, for the trail.
func (o *Order) StyleRevisions() []Event {
	out := []Event{}
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindStyleRevised {
			out = append(out, e)
		}
	}
	return out
}

// Waiver is the live waiver for a sample type, if the buyer agreed to drop it.
func (o *Order) Waiver(t SampleType) (Event, bool) {
	for _, e := range liveEvents(o.Events) {
		if e.Kind == KindWaived && e.Type == t {
			return e, true
		}
	}
	return Event{}, false
}

// Verify re-walks the order's hash chain.
func (o *Order) Verify() ChainResult {
	out := VerifyChain(o.Events)
	out.Order = o.ID
	return out
}

// ---------- plumbing ----------

// now is the recording clock, held in a variable so a test can pin it. It is
// never taken from a request.
var now = func() time.Time { return time.Now().UTC().Truncate(time.Second) }

func appendNote(note, extra string) string {
	if note == "" {
		return extra
	}
	return note + " · " + extra
}

func dedupeTypes(in []SampleType) []SampleType {
	seen := map[SampleType]bool{}
	out := []SampleType{}
	for _, t := range in {
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// orderID builds a readable identifier from the buyer, the PO and the style,
// which is what a merchandiser would say out loud.
func orderID(buyer, po, style string) string {
	parts := []string{}
	for _, raw := range []string{buyer, po, style} {
		if slug := slugify(raw); slug != "" {
			parts = append(parts, slug)
		}
	}
	if len(parts) == 0 {
		return "order"
	}
	return strings.Join(parts, "-")
}

func slugify(raw string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// freeID keeps identifiers unique when two orders slug to the same thing.
func (r *Register) freeID(base string) string {
	taken := map[string]bool{}
	for _, o := range r.Orders {
		taken[o.ID] = true
	}
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		candidate := base + "-" + strconv.Itoa(n)
		if !taken[candidate] {
			return candidate
		}
	}
}
