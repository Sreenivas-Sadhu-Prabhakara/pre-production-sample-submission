# Pre-Production Sample Submission & Approval Tracker

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools
for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/pre-production-sample-submission/

## What it does

An order dies in the sample stage. Proto, fit, SMS, size-set, PP, TOP and red-seal samples go back and
forth over email with versions, comments and courier AWBs, and nobody can say which sample is pending
whose approval. This keeps the whole run on one register per order.

Two facts hold it up.

**An approval belongs to a sample VERSION, never to a sample type.** v2 of the fit sample was approved,
a comment came in, v3 was made and couriered — a board that still says *fit sample: approved* releases
work against a garment the buyer has not seen. Here the approval is recorded against the version it was
given on, and a stage's standing is *derived* from its highest logged version. The moment v3 is logged
the fit sample stops reading as approved, and the board says in words that v2's approval is superseded
by v3 and does not cover it.

**The red seal releases bulk, and nothing else does.** It is an explicit entry against one version, with
the reference it arrived on. It is never inferred from an approval, from a green seal, or from a
"red-seal sample" stage reading approved — the seal is a decision somebody made, not a stage somebody
passed. It stops releasing bulk the moment a newer version of that sample is logged, or the style is
revised, because the sealed garment is then no longer the garment being cut. When bulk is not released
the board says so in capitals and lists what is blocking it.

Around those:

- **A register per order** — buyer, buying house, PO, style reference, ship date, and a sample plan
  chosen from proto, fit, SMS, size-set, PP, red-seal, TOP, shipment, test and photo.
- **Versions, submissions and AWBs** — a version can be dispatched more than once (a lost parcel remade
  and resent); both AWBs stay on the same version, the submit date is the first dispatch, and the
  courier days are not counted twice.
- **Required / submitted / not submitted kept apart** — a required stage with nothing logged is a
  **blocker**, not a clear row, and the board says *"this row is empty because nothing was submitted,
  not because nothing is needed."* A stage dropped by agreement is a **waiver with a recorded reason**;
  a stage can never be removed from the plan.
- **Ageing by whose court the ball is in** — custody legs across the sampling room, the courier, the
  buying house, the buyer and a test lab, pausing and resuming on each handover, with the elapsed total
  *and* the per-party split shown so nobody can hide inside the aggregate.
- **Style revisions** — when the garment changes mid-sampling, every approval taken against the earlier
  revision is marked as not covering the order, and a red seal given against it stops releasing bulk.
- **Every status names its source** — the version, the party and the date it was derived from.

## Who it's for

Garment export merchandisers and sampling rooms serving overseas buyers and buying houses, in India and
the Philippines. The units where one merchandiser runs six to twelve styles at once and the record of
what the buyer approved lives in a mail thread nobody can search in a hurry.

## The rules it implements

**There is no statute here and this tool does not pretend there is.** Sample submission and approval in
garment export is governed by the buyer's sampling manual, the purchase contract and the buying house's
procedure, not by any law of India or the Philippines. **No regulation, section number, form number or
rate is cited anywhere in this tool.** The rules below are *this tool's own stated rules*, written down
so you can hold them against your buyer's manual.

| Rule | What it means |
|---|---|
| An approval binds to a version | A decision is recorded against one sample version. A stage's status is derived from its highest logged version. An earlier approval stays on the record, is listed, and is named as superseded — and never makes the stage read as approved. |
| Only a red seal releases bulk | Explicit, against one version, with its reference. Never inferred. Void once a newer version of that sample is logged, or the style is revised. |
| Required ≠ submitted ≠ not submitted | Distinct states, plus "waived with a reason" and "not on the plan". A required stage with nothing logged is a blocker and says why it is empty. |
| A stage is never quietly dropped | Sample types can be added to the plan, never removed. Dropping one is a waiver entry that requires a reason. |
| Ageing accrues against the holder | Custody legs across sampling room, courier, buying house, buyer and lab; pauses and resumes on handover; elapsed total and per-party split both shown. |
| No dates means no ageing | A version with no dated entry reports that its ageing cannot be worked out and says plainly that this is **not nought days**. A version logged and never dispatched reads "logged, not submitted" and blocks. |
| The register is append-only | No edit, no delete. A correction is a new entry naming the one it supersedes; both are kept and the superseded one is struck through. |
| Recording time ≠ asserted date | The date an event happened is yours to assert and may be in the past; the moment it was recorded is this tool's clock and cannot be set from a form. A future event date is refused. |
| A version's history moves forward | An entry dated before the last entry on the same version is refused, so a comment cannot predate the dispatch it answers. |
| Nothing is decided that was never sent | A comment or decision against a version that never left the sampling room is refused. |
| Two AWBs are one version | A resend is a second dispatch on the same version, not a new version, and the courier days are not double-counted. |
| Every vocabulary is parsed | Sample types, parties, verdicts, seals and event kinds are validated server-side; an unrecognised value is refused, never stored as whatever text arrived. |

### Tamper-evidence

Each entry hashes the previous entry's hash together with its own content, under a tagged canonical form
(`sample-event-v1`), and the chain is re-walked on every read. Editing the data file by hand breaks the
chain, and the tool names the entry number where it broke and refuses to call the register verified.
There is a test that proves it by editing a serialised entry.

It detects editing in place. It does not stop somebody re-writing the chain end to end with the tool's
own code. The evidence in a dispute is still the buyer's email, the courier record and the signed sample
card; this register's value is that it points at them, in order, with the dates intact.

## Install and run

Go 1.25 or later. Standard library only — no dependencies.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/pre-production-sample-submission.git
cd pre-production-sample-submission
go build -o sample-tracker .

./sample-tracker                       # → http://127.0.0.1:8080
./sample-tracker -addr 127.0.0.1:9100 -data ~/Documents/sampling/nw-register.json
```

Checks:

```sh
gofmt -l .        # must print nothing
go vet ./...
go test ./...
```

Everything lives in one JSON file, written atomically (temp file, then rename) with mode `0600`, so a
crash leaves the previous good file intact. The tool makes **no outbound network connection of any
kind**: no telemetry, no update check, no mail, no buyer portal.

### Who can read your data

The data file is readable by the account that runs the tool, and by anyone with administrative access to
that machine or to wherever you put the file. It holds a buyer's correspondence references, your style
references and your PO numbers. The web interface binds to `127.0.0.1` and is not reachable from the
network unless you deliberately change `-addr`. Nothing is ever uploaded, and no identifier appears in
any log or exported filename.

## Scope and accuracy — what it does NOT do

- **It knows only what you typed in.** A sample you did not log cannot appear; a date typed wrongly
  stays wrong. The board shows the state of the record, not the state of the world.
- **It is connected to nothing.** It does not read mail, track a courier, or talk to a buyer's portal or
  a PLM system.
- **It is not a decision.** It reports what the register says. Whether to cut is a commercial judgement
  made by people with the contract in front of them.
- **It holds no images** — no sample photographs, comment sheets or tech packs. Each entry carries a
  *reference* pointing at where the thing itself is kept.
- **It cites no regulation**, because sample approval is contractual and not statutory. Nothing here is
  legal advice and nothing here makes anyone compliant with anything.
- **It is one machine's register.** There is no sync. Two people on two machines have two registers; a
  shared file on one machine or one shared folder, opened by one person at a time, is the working
  arrangement.

## The rest of the textile set

Each of these is deliberately narrow and none duplicates another's logic:

- **[Lab-Dip Approval Tracker](https://sreenivas-sadhu-prabhakara.github.io/lab-dip-approval-tracker/)** —
  the colour cycle that runs before and beside this one: Pantone standards, trial recipes, CIELAB
  readings, and which recipe got approved.
- **[Apparel Export Document Pack Generator](https://sreenivas-sadhu-prabhakara.github.io/apparel-export-document-pack-generator/)** —
  once bulk ships: proforma invoice, commercial invoice and packing list computed from one record.
- **[Boutique Measurement & Fitting Memory](https://sreenivas-sadhu-prabhakara.github.io/boutique-measurement-fitting-memory/)** —
  the same fitting problem at the other end of the trade: a tailor's own customers rather than an
  overseas buyer.

## Layout

```
main.go                     flags, embedded interface, loopback server
server.go                   stdlib net/http JSON API
store.go                    one local JSON file, atomic write, 0600
internal/sampling/          the whole domain, pure, no HTTP
  date.go                   calendar days, no clocks, no zones
  kinds.go                  sample types, parties, verdicts, seals
  event.go                  the append-only entry and its hash chain
  register.go               orders, validation, appending
  status.go                 version state and the derived type status
  ageing.go                 custody legs and the per-party split
  board.go                  the red-seal gate, the board, the trail
web/                        the local interface
docs/                       the explainer site (GitHub Pages)
```

MIT licensed.
