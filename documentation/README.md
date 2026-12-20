# Relay documentation

Carrier and channel documentation in one place. Written 19 Dec 2026.

| Folder | What is in it |
|---|---|
| [general/](general/) | [Status report, 19 Dec 2026](general/status-report-2026-12-19.md): is RCS working, Airtel testing, VIDEOCON codes |
| [sms/](sms/) | How SMS goes out over SMPP and how a failure code becomes a plain explanation |
| [rcs/](rcs/) | The five RCS carriers, what is built, what is not |
| [airtel/](airtel/) | Airtel SMS and RCS: status, test steps, both error code tables, [throughput and TPS/TRX terms](airtel/throughput.md), Airtel's own files |
| [videocon/](videocon/) | VIDEOCON SMS: the four code sheets, the full code table, gaps |

## The project itself

Architecture, data model, API routes and setup live in `docs/project/`
(start with `docs/project/README.md`). The carriers' own API documents are in
`docs/` (Airtel, Vi, Jio, Trustsignal).

## Never put credentials here

The repo is public on GitHub. Carrier passwords, tokens and keys belong only in
the server's `/opt/relay-test/*.env` or in `operator-admin`, which seals them
in the database.
