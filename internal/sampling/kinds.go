package sampling

import (
	"fmt"
	"sort"
	"strings"
)

// SampleType is one stage of the pre-production sample run. A buyer asks for
// some subset of these on a given order, in roughly this order, and each one
// has its own submissions, its own versions and its own approval.
type SampleType string

const (
	TypeProto    SampleType = "proto"
	TypeFit      SampleType = "fit"
	TypeSMS      SampleType = "sms"
	TypeSizeSet  SampleType = "size-set"
	TypePP       SampleType = "pp"
	TypeRedSeal  SampleType = "red-seal"
	TypeTOP      SampleType = "top"
	TypeShipment SampleType = "shipment"
	TypeTest     SampleType = "test"
	TypePhoto    SampleType = "photo"
)

// typeOrder is the order the board lists sample types in — the order a run
// normally goes through, so the earliest unresolved stage appears first.
var typeOrder = []SampleType{
	TypeProto, TypeFit, TypeSMS, TypeSizeSet, TypePP, TypeRedSeal,
	TypeTOP, TypeShipment, TypeTest, TypePhoto,
}

var typeLabels = map[SampleType]string{
	TypeProto:    "Proto / development sample",
	TypeFit:      "Fit sample",
	TypeSMS:      "Salesman sample (SMS)",
	TypeSizeSet:  "Size-set sample",
	TypePP:       "Pre-production (PP) sample",
	TypeRedSeal:  "Red-seal sample",
	TypeTOP:      "Top-of-production (TOP) sample",
	TypeShipment: "Shipment sample",
	TypeTest:     "Test / wash sample",
	TypePhoto:    "Photo sample",
}

// typeNotes say what each stage is for, shown beside it in the interface so a
// board does not need a glossary next to it.
var typeNotes = map[SampleType]string{
	TypeProto:    "First interpretation of the sketch or tech pack. Proves the idea, not the fit.",
	TypeFit:      "Measurement and fit against the size chart, usually in the base size.",
	TypeSMS:      "Salesman or showroom sample, made to sell the style into the buyer's range.",
	TypeSizeSet:  "One garment per size, to prove the grading across the size run.",
	TypePP:       "Made on the production line in bulk fabric and bulk trim, before cutting.",
	TypeRedSeal:  "The sample submitted to be sealed. Logging one is not the same as holding the seal.",
	TypeTOP:      "Pulled from the first bulk output, to prove bulk matches the sealed sample.",
	TypeShipment: "Retained from the packed shipment, often a buyer or buying-house requirement.",
	TypeTest:     "Sent for wash, shrinkage or lab testing rather than for visual approval.",
	TypePhoto:    "For the buyer's e-commerce or catalogue shoot, not a production gate.",
}

// AllTypes is the stage list in run order.
func AllTypes() []SampleType {
	out := make([]SampleType, len(typeOrder))
	copy(out, typeOrder)
	return out
}

// Label is the stage's name in the words a merchandiser uses.
func (t SampleType) Label() string {
	if label, ok := typeLabels[t]; ok {
		return label
	}
	return string(t)
}

// Note is the one-line explanation of what the stage proves.
func (t SampleType) Note() string { return typeNotes[t] }

// Rank is the stage's position in the run, used only for ordering a board.
func (t SampleType) Rank() int {
	for i, known := range typeOrder {
		if known == t {
			return i
		}
	}
	return len(typeOrder)
}

// ParseType reads a sample type, accepting the few spellings a form or an older
// data file might send. An unknown type is refused rather than invented,
// because a board row for a stage nobody recognises is worse than an error.
func ParseType(raw string) (SampleType, error) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, " ", "-")
	cleaned = strings.ReplaceAll(cleaned, "_", "-")
	switch cleaned {
	case "":
		return "", fmt.Errorf("no sample type given")
	case "sizeset", "size-set", "sizeing-set":
		return TypeSizeSet, nil
	case "redseal", "red-seal", "seal", "sealer":
		return TypeRedSeal, nil
	case "salesman", "sms", "showroom":
		return TypeSMS, nil
	case "pre-production", "preproduction", "pp":
		return TypePP, nil
	case "top", "top-of-production":
		return TypeTOP, nil
	}
	for _, known := range typeOrder {
		if string(known) == cleaned {
			return known, nil
		}
	}
	return "", fmt.Errorf("%q is not a sample type this tool knows", raw)
}

// Party is whoever is holding the sample — whose court the ball is in. Ageing
// is accrued against one of these, never against the calendar alone.
type Party string

const (
	// PartyMaker is the sampling room, the factory, us.
	PartyMaker Party = "maker"
	// PartyTransit is the courier. Nobody can act on the sample; the days are
	// still real and they belong to neither side's performance.
	PartyTransit Party = "transit"
	// PartyBuyingHouse is the buyer's agent or liaison office, which often
	// holds a sample for days before it reaches the buyer's technical team.
	PartyBuyingHouse Party = "buying-house"
	// PartyBuyer is the buyer themselves.
	PartyBuyer Party = "buyer"
	// PartyLab is a third-party testing laboratory.
	PartyLab Party = "lab"
	// PartyClosed is nobody: the version is decided and no clock runs on it.
	PartyClosed Party = "closed"
)

var partyLabels = map[Party]string{
	PartyMaker:       "sampling room",
	PartyTransit:     "courier",
	PartyBuyingHouse: "buying house",
	PartyBuyer:       "buyer",
	PartyLab:         "test lab",
	PartyClosed:      "nobody",
}

// Label is the party in plain words for a board.
func (p Party) Label() string {
	if label, ok := partyLabels[p]; ok {
		return label
	}
	return string(p)
}

// Holding is the party as a board phrase: "with the buyer", or for a decided
// version, that nobody is holding it at all.
func (p Party) Holding() string {
	if p == PartyClosed {
		return "decided — nobody is holding it"
	}
	return "with the " + p.Label()
}

// ParseParty reads a party, refusing one it does not know.
func ParseParty(raw string) (Party, error) {
	cleaned := Party(strings.ToLower(strings.TrimSpace(raw)))
	switch cleaned {
	case PartyMaker, PartyTransit, PartyBuyingHouse, PartyBuyer, PartyLab, PartyClosed:
		return cleaned, nil
	case "":
		return "", fmt.Errorf("no party given")
	}
	return "", fmt.Errorf("%q is not a party this tool knows", raw)
}

// AllParties lists the parties a sample can sit with, maker first.
func AllParties() []Party {
	return []Party{PartyMaker, PartyTransit, PartyBuyingHouse, PartyBuyer, PartyLab, PartyClosed}
}

// Verdict is what the buyer said about one submitted version. It is recorded
// against that version and nothing else.
type Verdict string

const (
	// VerdictApproved is an unqualified approval of this version.
	VerdictApproved Verdict = "approved"
	// VerdictApprovedWithComments approves this version subject to comments
	// that bulk must carry. It is an approval, and the comments are evidence.
	VerdictApprovedWithComments Verdict = "approved-with-comments"
	// VerdictRevise asks for a new version. This version is not approved.
	VerdictRevise Verdict = "revise-and-resubmit"
	// VerdictRejected refuses this version outright.
	VerdictRejected Verdict = "rejected"
)

var verdictLabels = map[Verdict]string{
	VerdictApproved:             "approved",
	VerdictApprovedWithComments: "approved with comments",
	VerdictRevise:               "revise and resubmit",
	VerdictRejected:             "rejected",
}

// Label is the verdict in plain words.
func (v Verdict) Label() string {
	if label, ok := verdictLabels[v]; ok {
		return label
	}
	return string(v)
}

// Approves reports whether the verdict lets work proceed on this version. It
// says nothing at all about bulk: only an explicit red seal releases bulk.
func (v Verdict) Approves() bool {
	return v == VerdictApproved || v == VerdictApprovedWithComments
}

// ParseVerdict reads a verdict, refusing one it does not know.
func ParseVerdict(raw string) (Verdict, error) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, " ", "-")
	cleaned = strings.ReplaceAll(cleaned, "_", "-")
	switch Verdict(cleaned) {
	case VerdictApproved:
		return VerdictApproved, nil
	case VerdictApprovedWithComments:
		return VerdictApprovedWithComments, nil
	case VerdictRevise:
		return VerdictRevise, nil
	case VerdictRejected:
		return VerdictRejected, nil
	}
	switch cleaned {
	case "":
		return "", fmt.Errorf("no verdict given")
	case "approved-with-comment", "approve-with-comments":
		return VerdictApprovedWithComments, nil
	case "revise", "resubmit", "revise-resubmit":
		return VerdictRevise, nil
	case "reject":
		return VerdictRejected, nil
	}
	return "", fmt.Errorf("%q is not a verdict this tool knows", raw)
}

// AllVerdicts lists the verdicts a decision can carry.
func AllVerdicts() []Verdict {
	return []Verdict{VerdictApproved, VerdictApprovedWithComments, VerdictRevise, VerdictRejected}
}

// Seal is the stamp a buyer puts on a sample. It is deliberately a separate
// field from the verdict, because they are separate facts: an approved sample
// is not a sealed sample, and bulk is released by the seal alone.
type Seal string

const (
	// SealNone is the normal case: a decision with no seal.
	SealNone Seal = "none"
	// SealGreen approves the sample for the next sampling stage. It does not
	// release bulk, whatever a board elsewhere may imply.
	SealGreen Seal = "green"
	// SealRed is the seal that releases bulk cutting. Nothing else does.
	SealRed Seal = "red"
	// SealGold is used by some buyers for the retained sealed counter-sample.
	// It is recorded as itself and releases nothing.
	SealGold Seal = "gold"
)

var sealLabels = map[Seal]string{
	SealNone:  "no seal",
	SealGreen: "green seal",
	SealRed:   "RED SEAL",
	SealGold:  "gold seal",
}

// Label is the seal in plain words.
func (s Seal) Label() string {
	if label, ok := sealLabels[s]; ok {
		return label
	}
	return string(s)
}

// ParseSeal reads a seal, refusing one it does not know. An empty string is
// SealNone: a decision form that sent no seal did not grant one.
func ParseSeal(raw string) (Seal, error) {
	cleaned := Seal(strings.ToLower(strings.TrimSpace(raw)))
	switch cleaned {
	case "", SealNone:
		return SealNone, nil
	case SealGreen, SealRed, SealGold:
		return cleaned, nil
	}
	return "", fmt.Errorf("%q is not a seal this tool knows", raw)
}

// AllSeals lists the seals a decision can carry.
func AllSeals() []Seal { return []Seal{SealNone, SealGreen, SealRed, SealGold} }

// sortTypes puts a set of sample types into run order.
func sortTypes(in []SampleType) []SampleType {
	out := make([]SampleType, len(in))
	copy(out, in)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rank() != out[j].Rank() {
			return out[i].Rank() < out[j].Rank()
		}
		return out[i] < out[j]
	})
	return out
}
