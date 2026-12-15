package sampling

import (
	"fmt"
	"strings"
)

// VersionState is where one sample version stands. It is a property of the
// version and of nothing else — never of the sample type it belongs to.
type VersionState string

const (
	// StateLogged means the version exists in the book and has not left.
	StateLogged VersionState = "logged"
	// StateInTransit means it is with a courier and nobody can act on it.
	StateInTransit VersionState = "in-transit"
	// StateWithBuyer means the buyer, their buying house or a lab has it and
	// has said nothing yet.
	StateWithBuyer VersionState = "with-buyer"
	// StateCommented means a comment came back with no formal verdict: the
	// sampling room has to act.
	StateCommented VersionState = "commented"
	// StateReturned means the sample is physically back with the sampling
	// room with nothing said about it yet.
	StateReturned VersionState = "returned"
	// StateRevise means the buyer formally asked for a new version.
	StateRevise VersionState = "revise"
	// StateRejected means the buyer refused this version.
	StateRejected VersionState = "rejected"
	// StateApproved means this version, and only this version, is approved.
	StateApproved VersionState = "approved"
)

var versionStateLabels = map[VersionState]string{
	StateLogged:    "logged, not submitted",
	StateInTransit: "in transit",
	StateWithBuyer: "awaiting the buyer",
	StateCommented: "commented — awaiting our revision",
	StateReturned:  "back with the sampling room",
	StateRevise:    "revise and resubmit",
	StateRejected:  "rejected",
	StateApproved:  "approved",
}

// Label is the version state in plain words.
func (s VersionState) Label() string {
	if label, ok := versionStateLabels[s]; ok {
		return label
	}
	return string(s)
}

// Submission is one dispatch of one version, with the courier and the AWB. A
// version can carry several: a parcel goes missing in Dhaka and a second one
// goes out against a second AWB, and both are the same version of the same
// sample. Two AWBs never make two versions.
type Submission struct {
	EventID    string `json:"eventId"`
	On         Date   `json:"on"`
	Courier    string `json:"courier,omitempty"`
	AWB        string `json:"awb,omitempty"`
	Note       string `json:"note,omitempty"`
	ReceivedOn Date   `json:"receivedOn"`
	ReceivedBy Party  `json:"receivedBy,omitempty"`
}

// VersionView is one version read back out of the register.
type VersionView struct {
	Type       SampleType   `json:"type"`
	Version    int          `json:"version"`
	StyleRev   int          `json:"styleRev"`
	StyleStale bool         `json:"styleStale"`
	State      VersionState `json:"state"`
	StateLabel string       `json:"stateLabel"`
	Party      Party        `json:"party"`
	PartyLabel string       `json:"partyLabel"`

	LoggedOn    Date         `json:"loggedOn"`
	SubmittedOn Date         `json:"submittedOn"`
	Submissions []Submission `json:"submissions"`
	Comments    []Event      `json:"comments"`
	Decision    *Event       `json:"decision,omitempty"`
	Seal        Seal         `json:"seal"`
	SealEvent   string       `json:"sealEvent,omitempty"`

	// Since is the date the state was derived from, and BasisEvent the entry
	// it came from. Every status in this tool can be traced back to one line
	// of the register.
	Since      Date   `json:"since"`
	BasisEvent string `json:"basisEvent"`
	Basis      string `json:"basis"`

	Superseded   bool   `json:"superseded"`
	SupersededBy int    `json:"supersededBy,omitempty"`
	Ageing       Ageing `json:"ageing"`
}

// Approved reports whether this version carries a live approval. It is asked
// of a version and can never be asked of a sample type.
func (v VersionView) Approved() bool { return v.State == StateApproved }

// movingEntries is one version's live entries with everything that lands after
// an approving decision left out. The dropped entries are still on the register
// and still in the trail; they simply no longer decide where the version stands
// or whose clock is running on it.
func (o *Order) movingEntries(t SampleType, version int) []Event {
	out := []Event{}
	closed := false
	for _, e := range liveEvents(o.Events) {
		if e.Type != t || e.Version != version {
			continue
		}
		if closed && e.Kind != KindDecision {
			continue
		}
		if e.Kind == KindDecision {
			closed = e.Verdict.Approves()
		}
		out = append(out, e)
	}
	return out
}

// Versions reads every logged version of one sample type back out of the
// register, oldest first.
func (o *Order) Versions(t SampleType, asOf Date) []VersionView {
	highest := o.HighestVersion(t)
	out := []VersionView{}
	for version := 1; version <= highest; version++ {
		if !o.versionLogged(t, version) {
			continue
		}
		out = append(out, o.version(t, version, highest, asOf))
	}
	return out
}

func (o *Order) version(t SampleType, version, highest int, asOf Date) VersionView {
	v := VersionView{
		Type: t, Version: version, State: StateLogged, Party: PartyMaker,
		Submissions: []Submission{}, Comments: []Event{}, Seal: SealNone,
		Superseded: version < highest,
	}
	if v.Superseded {
		v.SupersededBy = highest
	}

	// Entries that land after an approving decision stay on the record but no
	// longer move this version's state or its custody: an approved sample does
	// not go back into anybody's court because a further comment arrived — the
	// comment is answered by a new version.
	moving := map[string]bool{}
	for _, e := range o.movingEntries(t, version) {
		moving[e.ID] = true
	}

	var lastSubmission *Submission
	for _, e := range liveEvents(o.Events) {
		if e.Type != t || e.Version != version {
			continue
		}
		switch e.Kind {
		case KindLogged:
			v.LoggedOn = e.On
			v.StyleRev = e.StyleRev
			v.setState(StateLogged, e, "logged in the sampling room")
		case KindDispatched:
			sub := Submission{EventID: e.ID, On: e.On, Courier: e.Courier, AWB: e.AWB, Note: e.Note}
			v.Submissions = append(v.Submissions, sub)
			lastSubmission = &v.Submissions[len(v.Submissions)-1]
			if v.SubmittedOn.Zero() {
				v.SubmittedOn = e.On
			}
			if moving[e.ID] {
				v.setState(StateInTransit, e, "dispatched "+describeCourier(e))
			}
		case KindReceived:
			if lastSubmission != nil && lastSubmission.ReceivedOn.Zero() {
				lastSubmission.ReceivedOn = e.On
				lastSubmission.ReceivedBy = e.Party
			}
			if moving[e.ID] {
				v.setState(StateWithBuyer, e, "received by the "+e.Party.Label())
			}
		case KindHandover:
			switch {
			case !moving[e.ID]:
			case e.Party == PartyMaker:
				v.setState(StateReturned, e, "handed back to the sampling room")
			default:
				v.setState(StateWithBuyer, e, "handed to the "+e.Party.Label())
			}
		case KindComment:
			v.Comments = append(v.Comments, e)
			if moving[e.ID] {
				v.setState(StateCommented, e, "buyer comment "+describeReference(e))
			}
		case KindDecision:
			decision := e
			v.Decision = &decision
			v.Seal = e.Seal
			if e.Seal != SealNone {
				v.SealEvent = e.ID
			}
			switch {
			case e.Verdict.Approves():
				v.setState(StateApproved, e, e.Verdict.Label()+" "+describeReference(e))
			case e.Verdict == VerdictRejected:
				v.setState(StateRejected, e, "rejected "+describeReference(e))
			default:
				v.setState(StateRevise, e, "revise and resubmit "+describeReference(e))
			}
		}
	}

	v.StateLabel = v.State.Label()
	v.Party = stateParty(v.State, v.Party)
	v.PartyLabel = v.Party.Label()
	v.Ageing = o.AgeVersion(t, version, asOf)
	if v.StyleRev == 0 {
		v.StyleRev = 1
	}
	v.StyleStale = v.StyleRev < o.StyleRev()
	return v
}

func (v *VersionView) setState(state VersionState, from Event, basis string) {
	v.State = state
	v.Since = from.On
	v.BasisEvent = from.ID
	v.Basis = basis
}

func stateParty(state VersionState, fallback Party) Party {
	switch state {
	case StateInTransit:
		return PartyTransit
	case StateWithBuyer:
		return PartyBuyer
	case StateApproved:
		return PartyClosed
	case StateLogged, StateCommented, StateReturned, StateRevise, StateRejected:
		return PartyMaker
	}
	return fallback
}

func describeCourier(e Event) string {
	parts := []string{}
	if e.Courier != "" {
		parts = append(parts, "by "+e.Courier)
	}
	if e.AWB != "" {
		parts = append(parts, "AWB "+e.AWB)
	}
	if len(parts) == 0 {
		return "(no courier recorded)"
	}
	return strings.Join(parts, ", ")
}

func describeReference(e Event) string {
	if e.Reference != "" {
		return "(" + e.Reference + ")"
	}
	return ""
}

// ---------- sample type ----------

// TypeStatus is where a whole sample type stands on an order. It is always
// derived from the highest logged version and never stored, which is the point:
// an approval belongs to a version, so the moment a new version is logged the
// type stops reading as approved.
type TypeStatus string

const (
	// StatusNotRequired — the buyer does not ask for this stage on this order.
	StatusNotRequired TypeStatus = "not-required"
	// StatusWaived — required, then dropped by recorded agreement.
	StatusWaived TypeStatus = "waived"
	// StatusNotLogged — required and nothing has been logged. An empty row,
	// and a blocker. It is not the same thing as not required.
	StatusNotLogged TypeStatus = "not-logged"
	// StatusNotSubmitted — a version exists and has not gone anywhere.
	StatusNotSubmitted TypeStatus = "not-submitted"
	// StatusInTransit — with a courier.
	StatusInTransit TypeStatus = "in-transit"
	// StatusAwaitingBuyer — submitted, no answer yet.
	StatusAwaitingBuyer TypeStatus = "awaiting-buyer"
	// StatusAwaitingUs — commented or sent back; the sampling room owes a
	// new version.
	StatusAwaitingUs TypeStatus = "awaiting-revision"
	// StatusRejected — the latest version was refused.
	StatusRejected TypeStatus = "rejected"
	// StatusApproved — the latest version is approved, against the style
	// revision the order is at now.
	StatusApproved TypeStatus = "approved"
	// StatusApprovedStaleStyle — the latest version is approved, but it was
	// made against an earlier style revision, so the approval does not cover
	// the garment the order is now for.
	StatusApprovedStaleStyle TypeStatus = "approved-against-an-earlier-style"
)

var typeStatusLabels = map[TypeStatus]string{
	StatusNotRequired:        "not required",
	StatusWaived:             "waived by agreement",
	StatusNotLogged:          "REQUIRED — nothing logged",
	StatusNotSubmitted:       "logged, not submitted",
	StatusInTransit:          "in transit",
	StatusAwaitingBuyer:      "awaiting the buyer",
	StatusAwaitingUs:         "awaiting our revision",
	StatusRejected:           "rejected",
	StatusApproved:           "approved",
	StatusApprovedStaleStyle: "approved against an earlier style",
}

// Label is the status in plain words.
func (s TypeStatus) Label() string {
	if label, ok := typeStatusLabels[s]; ok {
		return label
	}
	return string(s)
}

// Blocks reports whether this status stops the order moving. "Nothing logged"
// blocks: on a board an empty row and a cleared row look alike, and only one of
// them is good news.
func (s TypeStatus) Blocks() bool {
	switch s {
	case StatusApproved, StatusWaived, StatusNotRequired:
		return false
	}
	return true
}

// TypeView is one sample type on one order, with every version under it.
type TypeView struct {
	Type     SampleType `json:"type"`
	Label    string     `json:"label"`
	Note     string     `json:"note"`
	Required bool       `json:"required"`

	Status      TypeStatus `json:"status"`
	StatusLabel string     `json:"statusLabel"`
	// Statement is the status as a sentence that names the version, the party
	// and the date it was derived from, so a chip can never travel without
	// its reason.
	Statement string `json:"statement"`
	Blocking  bool   `json:"blocking"`

	Latest           *VersionView  `json:"latest,omitempty"`
	Versions         []VersionView `json:"versions"`
	ApprovedVersions []int         `json:"approvedVersions"`
	Seal             Seal          `json:"seal"`
	Waiver           *Event        `json:"waiver,omitempty"`
	Ageing           Ageing        `json:"ageing"`
}

// TypeStatusOf derives the standing of one sample type on this order.
//
// This is the method the whole tool exists for. The status comes from the
// highest logged version and from nothing else. An approval on an earlier
// version stays on the record — it is listed in ApprovedVersions and it is in
// the trail — but it cannot make the type read as approved, because the sample
// the buyer approved is not the sample that is now in play.
func (o *Order) TypeStatusOf(t SampleType, asOf Date) TypeView {
	view := TypeView{
		Type: t, Label: t.Label(), Note: t.Note(),
		Required: o.Requires(t), Versions: []VersionView{}, ApprovedVersions: []int{}, Seal: SealNone,
	}
	view.Versions = o.Versions(t, asOf)
	for i := range view.Versions {
		if view.Versions[i].Approved() {
			view.ApprovedVersions = append(view.ApprovedVersions, view.Versions[i].Version)
		}
	}

	if waiver, ok := o.Waiver(t); ok {
		w := waiver
		view.Waiver = &w
	}

	switch {
	case len(view.Versions) == 0 && view.Waiver != nil:
		view.Status = StatusWaived
	case len(view.Versions) == 0 && !view.Required:
		view.Status = StatusNotRequired
	case len(view.Versions) == 0:
		view.Status = StatusNotLogged
	default:
		latest := view.Versions[len(view.Versions)-1]
		view.Latest = &latest
		view.Ageing = latest.Ageing
		view.Seal = latest.Seal
		switch latest.State {
		case StateLogged:
			view.Status = StatusNotSubmitted
		case StateInTransit:
			view.Status = StatusInTransit
		case StateWithBuyer:
			view.Status = StatusAwaitingBuyer
		case StateCommented, StateReturned, StateRevise:
			view.Status = StatusAwaitingUs
		case StateRejected:
			view.Status = StatusRejected
		case StateApproved:
			view.Status = StatusApproved
			if latest.StyleStale {
				view.Status = StatusApprovedStaleStyle
			}
		}
		if view.Waiver != nil && view.Status != StatusApproved {
			view.Status = StatusWaived
		}
	}

	view.StatusLabel = view.Status.Label()
	view.Blocking = view.Required && view.Status.Blocks()
	view.Statement = o.statement(view)
	return view
}

// Requires reports whether the order's sample plan asks for a type.
func (o *Order) Requires(t SampleType) bool {
	for _, required := range o.Required {
		if required == t {
			return true
		}
	}
	return false
}

// statement writes the status out as a sentence naming the version, the party
// and the date behind it, plus the superseded approval where there is one —
// which is the sentence that would have stopped the order being cut against the
// wrong sample.
func (o *Order) statement(view TypeView) string {
	var b strings.Builder
	b.WriteString(view.Label)

	switch view.Status {
	case StatusNotRequired:
		b.WriteString(": not required on this order. Nothing has been logged, and nothing is expected.")
		return b.String()
	case StatusWaived:
		if view.Waiver != nil {
			fmt.Fprintf(&b, ": waived by agreement on %s — %s", view.Waiver.On, view.Waiver.Note)
			if view.Waiver.Reference != "" {
				fmt.Fprintf(&b, " (%s)", view.Waiver.Reference)
			}
			b.WriteString(".")
			if len(view.Versions) > 0 {
				fmt.Fprintf(&b, " %d version(s) were logged before the waiver and stay on the register.", len(view.Versions))
			}
			return b.String()
		}
	case StatusNotLogged:
		b.WriteString(" is REQUIRED on this order and no version has been logged. ")
		b.WriteString("This row is empty because nothing was submitted, not because nothing is needed.")
		return b.String()
	}

	if view.Latest == nil {
		b.WriteString(": nothing logged.")
		return b.String()
	}
	latest := view.Latest
	fmt.Fprintf(&b, " v%d: %s", latest.Version, view.Status.Label())
	if latest.Basis != "" {
		fmt.Fprintf(&b, " — %s", latest.Basis)
	}
	if !latest.Since.Zero() {
		fmt.Fprintf(&b, ", dated %s", latest.Since)
	}
	holder := stateParty(latest.State, latest.Party)
	fmt.Fprintf(&b, ". %s%s", upperFirst(holder.Holding()), elapsedPhrase(latest.Ageing, holder))
	b.WriteString(".")
	if latest.Ageing.Reason != "" {
		fmt.Fprintf(&b, " %s", latest.Ageing.Reason)
	}
	if latest.Seal != SealNone {
		fmt.Fprintf(&b, " Carries a %s.", latest.Seal.Label())
	}
	if latest.StyleStale {
		fmt.Fprintf(&b, " Made against style revision %d; the order is now at revision %d, so this approval does not cover the garment being made.",
			latest.StyleRev, o.StyleRev())
	}

	// The superseded approval, said out loud. This is the line that keeps a
	// board honest when v2 was approved and v3 is in play.
	earlier := []int{}
	for _, version := range view.ApprovedVersions {
		if version != latest.Version {
			earlier = append(earlier, version)
		}
	}
	if len(earlier) > 0 && view.Status != StatusApproved && view.Status != StatusApprovedStaleStyle {
		fmt.Fprintf(&b, " An earlier version was approved (%s) and is superseded by v%d — that approval does not cover v%d.",
			versionList(earlier), latest.Version, latest.Version)
	}
	return b.String()
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func elapsedPhrase(a Ageing, holder Party) string {
	if !a.Dated {
		return ""
	}
	if holder == PartyClosed || a.Closed {
		return fmt.Sprintf(" after %d day(s)", a.TotalDays)
	}
	return fmt.Sprintf(" for %d day(s) of %d elapsed", a.DaysInCourt, a.TotalDays)
}

func versionList(versions []int) string {
	parts := make([]string, 0, len(versions))
	for _, v := range versions {
		parts = append(parts, fmt.Sprintf("v%d", v))
	}
	return strings.Join(parts, ", ")
}
