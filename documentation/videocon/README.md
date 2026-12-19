# VIDEOCON

VIDEOCON is an SMS operator Relay reaches over an SMPP bind: a `connections`
row whose carrier is `VIDEOCON`, sending with the India DLT TLVs (PE ID
`0x1400`, template id `0x1401`, PE-TM chain hash `0x1402`).

## What VIDEOCON sent, and where it is in the code

| File (in `source/`) | What it is | In Relay |
|---|---|---|
| `50 Error Code Description.xlsx` | Delivery error list: 46 network and handset codes with descriptions | Migration `00091`, all 46 |
| `S_errors.xlsx` | "Service errors": 132 codes, network plus DLT plus their own | Migration `00091`, all 131 failures (`0` = delivered) |
| `DLT error codes.xlsx` | DLT scrubbing: entity 70xx, preference 51xx, header 52xx, content 53xx, COMM 54xx, consent 55xx, PE-TM hash 56xx, Redis 40xx | Migration `00091`, all 54 |
| `T_Excel.xlsx` | DLT platform codes 600–669 ("transactional") | Migration `00091`, all 26 real codes; the reserved ranges have none, as they should |
| `API_Document.docx` | An HTTP send API (`/fe/api/v1/send`, `multiSend`, JSON and XML) | **Not used**: Relay sends over SMPP |

The sheets overlap, so 173 distinct codes in all, and **173 rules**. Full
table with each code's meaning in plain words: `error-codes.md`.

Commit `7fe4009` (14 Dec 2026) added them. The same commit holds every DLT
variable to 30 characters before sending (VIDEOCON 5312, DLT 635), except
link slots, so that failure is refused before the charge instead of after.

## Is it implemented correctly?

Yes, with two gaps that are not in the sheets:

1. **Submit refusals have no VIDEOCON rules.** The sheets are all receipt
   codes. A submit refused with VIDEOCON's own command_status (the capture
   `docs/videocon-submit-0x809.pcap` shows `0x809`) shows the customer
   "We could not work out why this message failed". Ask VIDEOCON for its
   `submit_sm_resp` code list.
2. **The carrier name must be exactly `VIDEOCON`** (any case) on the
   connection. Any other spelling gets none of the 173 rules.

Two mappings are judgement calls (5206, 5310). See `error-codes.md`.

## Not verified here

- Whether live VIDEOCON traffic actually produces these codes: the server's
  database could not be reached from this Mac on 19 Dec 2026 (no SSH entry
  for `hostinger-test`).
- The database tests for these rules (`internal/api/videocon_failures_test.go`)
  run only under `make test` on the server.
