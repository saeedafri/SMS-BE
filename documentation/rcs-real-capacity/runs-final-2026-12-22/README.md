# Final validation of the fix set, 22 Dec 2026 (OrbStack twin, fake Airtel; nothing live)

All runs are on the local OrbStack copy with the fake Airtel in `cmd/loadtest`. No real carrier, no real number.

| Run | Shape | Result |
|---|---|---|
| Latency at 10/s (`../runs-validate-2026-12-22/new2-lat10`) | 2c/8GB | ALL PASS |
| 10 lakh at 3,000/s (`new2-lat3000`) | 2c/8GB | ALL PASS |
| kill -9 of the API mid-run (`new2-killapi`) | 2c/8GB | money and settle-once checks pass; no duplicate; 891 left "sent" because the fake carrier gave up 1,024 webhooks while the API was dead; 12 sends held whose 202 was lost with the process |
| Postgres restart mid-run (`new2-pgrestart`) | 2c/8GB | only "every API send accepted" fails: 1,514 × 503 (retry) and 55 × 500. The 55 were `store: get template: 57P01`; now 503 too (`databaseUnavailable` in `internal/api/server.go`) |
| API container recreate (`new2-recreate`) | 2c/8GB | only "every API send accepted" fails (connections refused during the swap); lease hand-over clean |
| Linger A/B, 4 × 10 lakh at 3,000/s | 2c/8GB | 100 ms: 2,991/s and 2,644/s; 0 s: 2,981/s and 2,962/s; all ALL PASS. Run-to-run spread is larger than the difference: inconclusive, default stays 100 ms |
| 20 lakh API at 5,000 asked (`c4-api-5000`) | 4c/16GB | 4,609/s, ALL PASS |
| 12 campaigns, 21 lakh, unpaced (`c4-campaigns`) | 4c/16GB | NOT a stall: all 12 campaigns fanned out completely (server_log "campaign fanned out" × 12, sent+failed = recipients). Three more launches never reached Relay (Mac out of ephemeral ports: "can't assign requested address"), 37,303 receipts matched no message, the fake gave up 457 webhooks, 30 duplicate deliveries at the carrier. Same Mac/OrbStack port-exhaustion signature as the c2m8192 duplicate diagnosis; this harness cannot load unpaced campaigns at 4 cores honestly |
| Redis Lua scripts against real Redis | – | pass |
| DB tests against the migrated twin (`dbtests.log`) | – | all packages ok |
