# Status report, 19 Dec 2026: RCS, Airtel, VIDEOCON error codes

Checked against the code at `152cd18` (the live server runs `41f56a0`; the
commit between them changes only docs). Frontend contract pulled first:
`SMS-FE` was already up to date with `SAQIBJH/sms-platform-frontend`.

## 1. Is RCS working?

**The code works. It has not been proven against a real carrier.**

- All 30 Airtel, RCS and webhook unit tests pass locally. They run against
  stubs that copy each carrier's documented behaviour.
- No commit, doc or test records a real RCS message through any carrier.
- The live server is healthy (`/healthz`: Postgres, ClickHouse, Redis and the
  carrier check all up) and its RCS webhook route is mounted.
- Not checked: whether the live database holds an RCS carrier account. This
  Mac has no SSH entry or key for the server.

## 2. Have we tested with Airtel?

**No.** Every Airtel test runs against a stub. On 10 Sep 2026 the deployment
held no RCS vendor at all, and the 1 Oct go-live plan chose Trustsignal.

The Airtel adapter matches the Airtel IQ API doc for: capability (single and
bulk), template register and status, send (text and text with variables), and
every webhook event in the doc. Not built: media upload, typing indicator,
the brand and agent creation APIs, HMAC auth, AES payload encryption.

## 3. Can we test with Airtel?

**Yes, once four things are done.** The credentials exist, and the code and
the `operator-admin` test command are ready.

1. **Rotate the Airtel credentials first (urgent).** `docs/Account Details.docx`
   has the Airtel IQ portal login and the API username and password in plain
   text. It was committed on 3 Nov 2026, and `github.com/saeedafri/SMS-BE` is
   **public**. Anyone could have read them. Ask
   IQservicesupport@Airtel.com to reset the API credentials, change the portal
   password, and remove the file from the repo and its history.
2. Build the token as `base64("username:password")`. The CLI prompt says "the
   blob Airtel issued", which is misleading for these credentials.
3. Ask Airtel to register our webhook URL; without it no delivery report
   arrives and every message ends `expired` and refunded.
4. Run the test from the server, not a laptop, in case Airtel allowlists IPs.

Exact steps: `../airtel/README.md`.

I did not call Airtel myself. Doing so means logging in to a third party's
production system with a password, and that is for you to do.

## 4. Are VIDEOCON's error codes implemented correctly?

**Yes.** All 173 codes in the four sheets (delivery list, S_errors, DLT error
codes, T_Excel 600–669) have a rule, and each rule's meaning matches the
sheet. The DLT 30-character variable limit is enforced before sending. Gaps,
neither in the sheets:

- VIDEOCON's **submit** refusal codes (e.g. `0x809` in the captured submit)
  have no rule, so they show as "unmapped". Ask VIDEOCON for that list.
- The rules work only if the connection's carrier is named exactly `VIDEOCON`.

Airtel's SMS sheet (received 15 Dec) is also fully handled: 128 of its 129 codes
have an Airtel rule, and the last one (88, throttled) is handled by the general rule.

## 5. Documents received and where they are

| File | From | Kept in |
|---|---|---|
| Error Code Sheet Updated.xlsx | Airtel (SMS) | `airtel/source/` |
| Airtel IQ - RCS API Documentation (1).docx | Airtel (RCS) | `airtel/source/` |
| 50 Error Code Description.xlsx | VIDEOCON | `videocon/source/` |
| S_errors.xlsx | VIDEOCON | `videocon/source/` |
| DLT error codes.xlsx | VIDEOCON | `videocon/source/` |
| T_Excel.xlsx | VIDEOCON | `videocon/source/` |
| API_Document.docx | probably VIDEOCON (HTTP API, not used) | `videocon/source/` |

`docs/Account Details.docx` (credentials) is deliberately **not** copied here.
