# Relay documentation

Carrier and channel documentation in one place. Written 19 Dec 2026.

| Folder | What is in it |
|---|---|
| [general/](general/) | [Status report, 19 Dec 2026](general/status-report-2026-12-19.md): is RCS working, Airtel testing, VIDEOCON codes |
| [throughput-study/architecture-and-tests.md](throughput-study/architecture-and-tests.md) | **Start here for throughput:** the architecture as production runs it, Kafka's real status (built, off), every machine tested (2/4/8 vCPU, 8/16 GB) and what each carried |
| [throughput-study/hundred-crore.md](throughput-study/hundred-crore.md) | 100 crore a day, SMS or RCS: every scenario, each operator's documented limits, what we send and receive, what to ask the operators |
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
