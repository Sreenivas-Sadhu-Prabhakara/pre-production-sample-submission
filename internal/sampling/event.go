package sampling

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// EventKind is what happened. Every fact in this tool is one of these, appended
// to an order's register and never altered afterwards.
type EventKind string

const (
	// KindLogged books a new sample version into the register. It records
	// that the version exists; it does not say it went anywhere.
	KindLogged EventKind = "logged"
	// KindDispatched sends a version out, with the courier and the AWB. A
	// version can be dispatched more than once — a parcel goes missing and is
	// remade — and each dispatch is its own event with its own AWB.
	KindDispatched EventKind = "dispatched"
	// KindReceived records the other side confirming receipt, which is when
	// their clock starts.
	KindReceived EventKind = "received"
	// KindHandover moves custody without a courier: the buying house passes
	// it to the buyer's technical team, a visiting QA takes it at the factory.
	KindHandover EventKind = "handover"
	// KindComment records a buyer comment arriving. The ball comes back to
	// the sampling room; the comment itself is the evidence.
	KindComment EventKind = "comment"
	// KindDecision records a verdict on one version, and the seal if any.
	KindDecision EventKind = "decision"
	// KindWaived records that a required sample type was dropped by buyer
	// agreement, with the reason and who agreed it. A waiver is never silence.
	KindWaived EventKind = "waived"
	// KindStyleRevised records the order's style changing mid-sampling, which
	// is the event that can strand an approval against an older garment.
	KindStyleRevised EventKind = "style-revised"
	// KindNote records something worth having on the record that changes no
	// status. It is also how a correction withdraws an earlier fact outright.
	KindNote EventKind = "note"
)

var eventKindLabels = map[EventKind]string{
	KindLogged:       "sample version logged",
	KindDispatched:   "dispatched",
	KindReceived:     "received",
	KindHandover:     "handed over",
	KindComment:      "buyer comment received",
	KindDecision:     "decision",
	KindWaived:       "waived by agreement",
	KindStyleRevised: "style revised",
	KindNote:         "note",
}

// Label is the event kind in plain words.
func (k EventKind) Label() string {
	if label, ok := eventKindLabels[k]; ok {
		return label
	}
	return string(k)
}

// ParseKind reads an event kind, refusing one it does not know.
func ParseKind(raw string) (EventKind, error) {
	cleaned := EventKind(strings.ToLower(strings.TrimSpace(raw)))
	switch cleaned {
	case KindLogged, KindDispatched, KindReceived, KindHandover,
		KindComment, KindDecision, KindWaived, KindStyleRevised, KindNote:
		return cleaned, nil
	case "":
		return "", fmt.Errorf("no event kind given")
	}
	return "", fmt.Errorf("%q is not an event this tool records", raw)
}

// versionedKinds are the events that belong to one sample version. The rest
// belong to the order as a whole.
func (k EventKind) versioned() bool {
	switch k {
	case KindLogged, KindDispatched, KindReceived, KindHandover, KindComment, KindDecision:
		return true
	}
	return false
}

// CanonicalVersion tags the hash input. Adding a field to Event later means a
// new tag; entries written under this tag keep hashing under this tag, so an
// existing chain does not read as broken the day the struct grows.
const CanonicalVersion = "sample-event-v1"

// Event is one appended fact. There is no edit path and no delete path in this
// tool: a correction is a new event that names the one it supersedes, and both
// stay on the record.
//
// Two dates sit side by side on purpose. RecordedAt is this tool's own clock at
// the moment the entry was appended and cannot be supplied by the caller. On is
// the date the operator asserts for the event itself — the date on the courier
// manifest, the date on the buyer's email — and it is the one a board reasons
// from. In a chargeback the gap between the two is itself information.
type Event struct {
	ID         string    `json:"id"`
	Seq        int       `json:"seq"`
	Kind       EventKind `json:"kind"`
	RecordedAt time.Time `json:"recordedAt"`
	On         Date      `json:"on"`

	Type    SampleType `json:"type,omitempty"`
	Version int        `json:"version,omitempty"`

	Party   Party  `json:"party,omitempty"`
	Courier string `json:"courier,omitempty"`
	AWB     string `json:"awb,omitempty"`

	Verdict Verdict `json:"verdict,omitempty"`
	Seal    Seal    `json:"seal,omitempty"`

	StyleRev  int    `json:"styleRev,omitempty"`
	Reference string `json:"reference,omitempty"`
	Author    string `json:"author,omitempty"`
	Note      string `json:"note,omitempty"`

	Supersedes string `json:"supersedes,omitempty"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Canonical is the exact bytes that get hashed. It is written by hand rather
// than by marshalling the struct, so a change to a JSON tag or to Go's field
// ordering cannot silently change what a stored hash was taken over.
func (e Event) Canonical() string {
	var b strings.Builder
	write := func(key, value string) {
		b.WriteString(key)
		b.WriteByte('=')
		// A tab can never appear in a field value, so it is a safe separator
		// and a note containing a newline cannot forge a field boundary.
		b.WriteString(strings.ReplaceAll(strings.ReplaceAll(value, "\t", " "), "\n", "\\n"))
		b.WriteByte('\t')
	}
	write("v", CanonicalVersion)
	write("id", e.ID)
	write("seq", strconv.Itoa(e.Seq))
	write("kind", string(e.Kind))
	write("recordedAt", e.RecordedAt.UTC().Format(time.RFC3339))
	write("on", e.On.String())
	write("type", string(e.Type))
	write("version", strconv.Itoa(e.Version))
	write("party", string(e.Party))
	write("courier", e.Courier)
	write("awb", e.AWB)
	write("verdict", string(e.Verdict))
	write("seal", string(e.Seal))
	write("styleRev", strconv.Itoa(e.StyleRev))
	write("reference", e.Reference)
	write("author", e.Author)
	write("note", e.Note)
	write("supersedes", e.Supersedes)
	return b.String()
}

// chainHash is the hash this event should carry, given the one before it.
func chainHash(prevHash string, e Event) string {
	sum := sha256.Sum256([]byte(prevHash + "\n" + e.Canonical()))
	return hex.EncodeToString(sum[:])
}

// ChainBreak names where a register stopped verifying.
type ChainBreak struct {
	Seq      int    `json:"seq"`
	EventID  string `json:"eventId"`
	Reason   string `json:"reason"`
	Expected string `json:"expected"`
	Found    string `json:"found"`
}

// ChainResult is the outcome of re-walking an order's register.
type ChainResult struct {
	Order  string      `json:"order"`
	Events int         `json:"events"`
	Intact bool        `json:"intact"`
	Tag    string      `json:"tag"`
	Break  *ChainBreak `json:"break,omitempty"`
}

// VerifyChain re-computes every hash in order and reports the first entry that
// does not match. This is the whole of the tamper-evidence claim: each entry
// hashes the previous entry's hash together with its own content, so changing
// a buyer comment that was logged in March breaks every hash after it, and the
// break is reported at the entry where it starts.
//
// It proves nobody edited the file by accident or in a hurry. It does not stop
// somebody who re-writes the whole chain deliberately; for that the evidence is
// the buyer's own email, and this register is what points at it.
func VerifyChain(events []Event) ChainResult {
	out := ChainResult{Events: len(events), Intact: true, Tag: CanonicalVersion}
	prev := ""
	for i, e := range events {
		switch {
		case e.Seq != i+1:
			out.Intact = false
			out.Break = &ChainBreak{Seq: i + 1, EventID: e.ID, Reason: "entry is out of sequence",
				Expected: strconv.Itoa(i + 1), Found: strconv.Itoa(e.Seq)}
			return out
		case e.PrevHash != prev:
			out.Intact = false
			out.Break = &ChainBreak{Seq: e.Seq, EventID: e.ID,
				Reason: "entry does not follow the one before it", Expected: prev, Found: e.PrevHash}
			return out
		}
		want := chainHash(prev, e)
		if e.Hash != want {
			out.Intact = false
			out.Break = &ChainBreak{Seq: e.Seq, EventID: e.ID,
				Reason: "entry content does not match its hash", Expected: want, Found: e.Hash}
			return out
		}
		prev = e.Hash
	}
	return out
}

// liveEvents drops the entries that a later correction superseded, keeping the
// chain order of the rest. The superseded entries stay in the register and are
// still hashed; they simply no longer say anything about status.
func liveEvents(events []Event) []Event {
	superseded := make(map[string]bool, len(events))
	for _, e := range events {
		if e.Supersedes != "" {
			superseded[e.Supersedes] = true
		}
	}
	out := make([]Event, 0, len(events))
	for _, e := range events {
		if !superseded[e.ID] {
			out = append(out, e)
		}
	}
	return out
}

// SupersededIDs is the set of entries a correction has replaced, so the trail
// can strike them through rather than hide them.
func SupersededIDs(events []Event) map[string]string {
	out := map[string]string{}
	for _, e := range events {
		if e.Supersedes != "" {
			out[e.Supersedes] = e.ID
		}
	}
	return out
}
