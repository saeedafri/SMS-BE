# SMS

Relay sends SMS to Indian operators over SMPP 3.4 binds. Each bind is an
operator connection (`connections` table), configured from the operator console
(`/v1/operator/connections`). Operators with their own code sheets: AIRTEL and
VIDEOCON.

## Path of one message

1. `POST /v1/messages` or a campaign page runs the send gate: DLT template and
   header, DND, balance, frequency cap. An India DLT variable over 30
   characters is refused here, before any charge.
2. Money is held, the message is written `queued`, and the route
   (`routes` table, country × channel) picks a bind.
3. `submit_sm` carries the DLT TLVs: `0x1400` PE ID, `0x1401` template id,
   `0x1402` PE-TM chain hash (`internal/connector/smpp.go`).
4. `submit_sm_resp`: status 0 means `accepted` ("sent"). Anything else is
   `carrier_rejected` and refunded. Its code is stored as hex, e.g. `0x00002336`.
5. `deliver_sm` (the receipt) → `delivered` keeps the charge; `undelivered` /
   `expired` refunds. Its code is stored as `STAT:err`, e.g. `UNDELIV:027`.
6. No receipt within the validity window: the reconciler marks it `expired`
   and refunds.

## How a failure code becomes a plain explanation

Rules live in the `failure_reasons` table and are resolved when read
(`internal/domain/failures/failures.go`), so editing a rule changes past
messages too. First match wins:

1. a rule for this **route** and exact code;
2. a rule for this **carrier** (vendor) and exact code. For a receipt the
   carrier rule matches the `err` value alone, ignoring `stat` and leading
   zeros;
3. a general rule for the channel and source, exact code;
4. a general prefix rule (`UNDELIV`, `REJECTD`, `EXPIRED`, `DELETED`, `UNKNOWN`).

No match means "unmapped": the customer sees "We could not work out why this
message failed" and the raw code is kept, so it can be counted and given a rule.

Sources: `gate` (our own refusal), `smpp_submit`, `smpp_receipt`, `rcs_vendor`,
`whatsapp`, `email`.

## Per operator

| Operator | Sheet(s) | Rules | Details |
|---|---|---|---|
| AIRTEL | SKV, DLT, DLT CTA, ABMS | 135 (migration `00094`) | `../airtel/sms-error-codes.md` |
| VIDEOCON | delivery list, S_errors, DLT, T_Excel | 173 (migration `00091`) | `../videocon/error-codes.md` |
| any other | — | general SMPP rules (migration `00081`) | — |

## Elsewhere in the repo

- `docs/project/WORKFLOWS.md`: the send, receipt and settlement flows in detail.
- `docs/videocon-submit-0x809.pcap`: a captured VIDEOCON submit with all three DLT TLVs.
- `cmd/smpp-uat-probe`: a tool to probe an operator's bind.
