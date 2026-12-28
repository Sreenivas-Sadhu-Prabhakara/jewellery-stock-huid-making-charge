# Jewellery Stock, HUID &amp; Making-Charge Biller

A free, single-binary tool for small gold and silver jewellers. It keeps stock by purity, gross and net weight and recorded HUID; it bills from **the day's metal rate you type in**, stamped onto the bill at the moment of billing; it does making charges per gram or flat; and it prints an invoice that shows the customer exactly how every figure on it was reached.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. **It makes no outbound network call of any kind** — there is no metal-rate feed in it.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source software for micro and small businesses.

## What it does

Every gold bill is the same sum done by hand under pressure: the day's rate times the net weight times the purity, plus making, plus GST. Get one step wrong and you have either underquoted your own stock or overcharged somebody who can check it on their phone while standing at your counter.

- **Stock by weight and purity.** Each piece carries a tag, a purity grade, a *gross* weight, the weight of whatever comes off it (stones, beads, thread, lac), and the *net* weight the metal is priced on. The net is **derived** from the other two and never typed, so the deduction is always visible and always adds up. It also carries the HUID as printed, what you paid, where it is kept, and the making charge you normally ask.
- **The day's rate, typed in.** Once a day, per metal, as the rate **per gram of fine metal**. Every purity is priced from it by its own fineness. The moment you type a figure the tool shows what it makes a gram of 22K, 18K and the rest — so a caratage rate typed into the fine-metal box is obvious on the screen rather than on somebody's bill.
- **The rate frozen at the moment of billing.** The rate, the fineness, the making basis and the tax rates are *copied onto* the document as they stood. Gold moves tomorrow; last week's invoice does not. A test issues a bill, then moves the rate up, down, backwards and over the bill's own day, changes the fineness and every tax rate, and asserts the issued document is byte-for-byte identical.
- **Price it before you commit.** The counter can price a whole bill, with its full derivation, recording nothing. Only issuing it puts it on the register.
- **An append-only invoice register.** No edit path, no delete path, no back-dating. A mistake is put right by a **correction**: a new document naming the one it supersedes and saying why. Both stay and both print. The day's takings are replayed from the documents every time; there is no stored running total.
- **Stock valued on one stated basis.** Cost, or the metal rate in force on the day — chosen explicitly, printed on every valuation, never mixed. A piece that cannot be valued on the chosen basis is **named** and left out, never counted as nought.
- **A HUID board.** The unsold stock sorted into recorded / not recorded / not in HUID shape, with a HUID recorded against two pieces surfaced as something to look at.

### A bill, worked out in front of the customer

This is the tool's own printed output:

```
1. Plain bangle   [tag B-101]
   HUID: AB1234  (recorded as printed on the piece; not verified by this tool)
   Purity: 22 carat gold · 916/1000 fine
   Weight: gross 12.500 g   less 2.300 g (kundan stones)   net 10.200 g
   Gold rate used: Rs 7500.00 per gram of FINE metal, for 2026-12-15
   which is Rs 6870.00 per gram at 22K
   How this line was worked out:
     gross 12.500 g − 2.300 g deducted = net 10.200 g
     gold rate ₹7500.00 per gram fine × 916/1000 fine = ₹6870.00 per gram at 22K
     ₹7500.00 per gram fine × 10.200 g × 916 ÷ 1000000 = ₹70074.00 metal value (half-up to the nearest paisa)
     stones charged separately: ₹2000.00
     making ₹500.00 per gram × 10.200 g charged = ₹5100.00
     GST on goods: ₹72074.00 × 3.00% = ₹2162.22
     GST on making: ₹5100.00 × 3.00% = ₹153.00
     line total ₹79489.22
```

₹6,870.00 a gram times 10.2 grams is ₹70,074.00, and the customer can check it. **Both rates are 3.00%, which that shop entered and confirmed** — this tool ships no GST rate at all. On a jeweller's own sale, GST is 3% of the whole transaction value, making charge included (GST Council FAQ, see the rules table); before 29 December 2026 this example wrongly showed 5% on making.

### The arithmetic is in integers

There is no floating-point number anywhere in this tool's money path. Weights are whole **milligrams** (a jewellery scale reads 10.235 g, which is exactly 10,235 mg). Rates and amounts are whole **paise**. Purity is a **fineness in parts per thousand**. A value is one integer multiplication and *one* division:

```
metal value = rate per gram of fine metal × weight in mg × fineness
              ÷ (1000 mg/g × 1000 per mille)
```

rounded **half away from zero to the nearest paisa**, once per amount, never to a running total — so the lines on a bill add up to its total exactly, with no crumb to absorb. The rounding mode is printed on every bill.

## Who it's for

Small gold and silver jewellers in **India** who bill by weight with making charges: the single-counter shop, the family showroom, the goldsmith who also sells. The ones where the person who prices the bangle is also the person who runs the shop.

## The named rules it implements

This tool is deliberately thin on regulation. It names two real things and asserts nothing about either beyond what it actually does.

| Rule / instrument | What this tool does with it |
| --- | --- |
| **BIS Hallmarking — the HUID** | **Records it.** The code is kept as printed on the piece and shape-checked at six alphanumeric characters. It is **not** verified against BIS or anything else, **not** generated, and there is **no check-digit algorithm** in this tool. It takes **no view on which pieces require hallmarking** — that is regulation and it is not this tool's to state. |
| **GST on jewellery (India)** | **Named, no rate shipped.** Three separate user-editable rates — on the goods, on making charges, on a hallmarking charge — each starting at nought and **unconfirmed**, each labelled *check current rules*. Until every rate a bill uses is confirmed by you, that bill prints **DRAFT** and is not a final tax invoice. |
| **GST on the making charge** — GST Council sectoral FAQ, gems and jewellery, Question 7 and the job-work answer: <https://gstcouncil.gov.in/sites/default/files/2024-02/sectoral-fq-gems-jewellery.pdf> (read 29 December 2026; 3% from 1 July 2017, still 3% after the rate changes of 22 September 2025). The 5% for job work on Chapter 71 goods other than diamonds still stands in Notification 15/2025-Central Tax (Rate), 17 September 2025, serial 26(ii)(i) of heading 9988 (2.5% central tax) | **Stated beside the rates.** On your own sale, GST is 3% of the total transaction value whether making is shown separately or not; 5% is only for a job worker's charge on gold someone else supplied, which this tool does not bill. If your saved making rate differs from your goods rate, the settings screen says so and offers to copy the goods rate across, unconfirmed. |
| **BIS gold grades** — IS 1417, BIS hallmarking FAQ Q4: <https://www.bis.gov.in/hallmarking-overview/hallmarking-faqs/hallmarking-faq/?lang=en> (checked 22 December 2026) | **Seeded, unconfirmed:** 14K585, 18K750, 20K833, 22K916, 23K958, 24K995; 9K375 as a voluntary grade. Until 29 December 2026 the seed was carat ÷ 24 (14K 583, 24K 1000, no 23K); a data file still holding those is named on the settings screen with one button to take the BIS figures. |
| **Your BIS registration number** | Recorded as you type it and printed on the bill, labelled as recorded and not verified. |
| **GSTIN, yours and the customer's** | Recorded as typed. Not validated, not looked up. |

**No fee, penalty, exemption, threshold or deadline appears anywhere in this repository.** Not one.

### A piece with no HUID recorded reads as *not recorded*

Three states, and the words are the point:

- **Recorded** — a code of the right shape is on the register. *Not* a finding that the piece is compliant.
- **Not recorded** — this register has no HUID for it. **Not** a finding that the piece is unhallmarked, and **not** a finding about compliance in either direction.
- **Recorded but not in HUID shape** — something was entered that is not six alphanumeric characters. Shouted about on screen and on the bill rather than quietly treated as absent, because a mistyped code reading as "no code" is wrong in both directions.

### GST: nought and unconfirmed is a refusal to guess

Which rate applies to your shop on a given day, and what a hallmarking charge recovered from the customer is, turn on notifications and on facts only your shop knows. A guessed rate on a tax invoice is worse than no rate, because the invoice looks finished. One thing is settled and the tool says it beside the rates: on your own sale, the making charge is part of the one 3% on the whole value, not a separate 5% supply (GST Council FAQ, Question 7). 5% is for job work.

So: three rates, each with a box for where you got it, each with a tick. A shop whose accountant says all three are the same number enters it three times and ticks each. **The DRAFT gate is structural** — it is the only thing that makes a final invoice possible. Every rate, and the making-charge rule with its source, lives in exactly one file, `internal/jewel/params.go`, and that file is the whole of what this tool believes about tax.

### The invoice layout is this tool's own

**The field order, the headings and the way the derivation is set out are THIS TOOL'S OWN WORKING LAYOUT.** It is not a prescribed form, it is not a published format, and nobody has approved it. We could not source a prescribed field layout for a jewellery tax invoice that we could reproduce with confidence, so rather than invent one and let the page imply it was official, the layout is disclosed as ours — on the face of every printed bill, in the interface, in the explainer and here.

Before you hand one to a customer or put it in front of an auditor, check it against the particulars your own rules require on a tax invoice and against what your accountant tells you. The layout lives in exactly one file, `internal/jewel/layout.go`.

The invoice numbering — `INV-<year>-<nnnn>` and `CRN-<year>-<nnnn>`, sequential and never reused — is likewise this tool's own series, not a prescribed one.

### Purity is yours

You define the grades and the fineness you bill at. The gold grades shipped are the BIS grades — 14K585, 18K750, 20K833, 22K916, 23K958, 24K995 — each carrying its source, plus 9K375 as a voluntary grade. If your 24 carat stock is marked 999, add that grade yourself. **None of them ships confirmed**: an unconfirmed grade still bills, but the bill stays a draft until you have checked the fineness against the mark on your own stock. Bills already issued keep the fineness they were billed at, whatever you change here.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o jewellery-stock-huid-making-charge .
./jewellery-stock-huid-making-charge

# or run it straight from the source directory
go run .

# choose a different port or data file
./jewellery-stock-huid-making-charge -addr 127.0.0.1:8631 -data ~/shop-book.json
```

Then open <http://127.0.0.1:8631/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8631` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./jewellery-stock-huid-making-charge-data.json` | Path to the local data file. |

Run the tests with `go test ./...`.

Start under **Shop, purity & GST**: enter the shop's details, confirm the purity grades you actually bill at, and enter and tick your GST rates. Then enter the day's rate, add your stock, and bill.

## Where your data is stored, and who can read it

In the single JSON file named by `-data`. It holds **your whole stock, what you paid for it, your customers' names and places, and every bill you have issued.** The path is printed at startup and shown in the interface.

It is written with **owner-only permissions (0600)**, so the account that runs the tool is the only account that can read it — **plus anyone with administrator or root rights on that machine, and anyone who can read your backups.** Nobody else, and no server: there is no account, no sync and no cloud here. Back it up by copying that one file, and treat the copy as the customer list it is.

It is written atomically — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had. A data file that will **not** parse *stops* the tool rather than starting over from empty: a working-looking tool with no history is a worse outcome than an error message.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font, and no metal-rate feed. Customer names never appear in a log line or in an exported filename; a downloaded bill is named by its document number and nothing else.

## Scope and accuracy

**It does not fetch the metal rate and never will.** The owner enters it. That is the design, not a limitation to be fixed later.

**It ships no GST rate.** Nought and unconfirmed is a refusal to guess. It states one rule — making is taxed with the goods at 3% on your own sale — and does not bill job work.

**It takes no view on hallmarking obligations.** Which pieces require hallmarking, which are exempt, what a mark means, what any of it costs and what happens if you get it wrong — none of that is in this tool in any form.

**It verifies nothing against anybody.** Not the HUID, not your GSTIN, not the customer's. Everything typed in is recorded as typed and labelled as recorded.

**It is not an accounting system.** No ledger, no purchase flow beyond what you paid per piece, no old-gold exchange, no part payment, no customer account. It bills, it keeps the bills, and it values the stock.

**Making per gram is charged on the same weight the metal is** — net plus wastage where wastage is charged — and every line says so in words. If your shop charges making on the net weight instead, set wastage to nought and add it yourself, or change the one function in `internal/jewel/price.go` that decides it.

**It knows only what you typed in.** A piece you did not add cannot appear, and a weight typed wrongly stays wrong.

This is a billing and stock aid. It is not legal or tax advice, it is not a filing service, it submits nothing on your behalf, and it is connected to no government system. Confirm every rate and every requirement with your own accountant and with the authority concerned before you rely on anything here.

MIT licensed.
