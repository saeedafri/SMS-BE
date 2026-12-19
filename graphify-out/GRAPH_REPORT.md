# Graph Report - SMS-BE  (2026-12-19)

## Corpus Check
- Large corpus: 655 files · ~1,088,886 words. Semantic extraction will be expensive (many Claude tokens). Consider running on a subfolder.

## Summary
- 10934 nodes · 55293 edges · 603 communities (421 shown, 182 thin omitted)
- Extraction: 86% EXTRACTED · 14% INFERRED · 0% AMBIGUOUS · INFERRED: 7490 edges (avg confidence: 0.78)
- Token cost: 0 input · 0 output

## Community Hubs (Navigation)
- internal/api/operator_sends_test (+413 files)
- internal/store/audience (+63 files)
- internal/api/verify_template_match_test (+100 files)
- internal/api/account_test (+62 files)
- internal/gen/api/control.gen (+1 files) #1
- internal/sending/campaign_rcs_test (+60 files)
- internal/api/testsupport_test (+59 files)
- internal/sending/coalesce (+38 files)
- internal/store/messages (+38 files)
- internal/store/analytics (+48 files)
- internal/sending/link_variable_test (+26 files)
- internal/api/links (+22 files)
- internal/api/developer (+31 files)
- internal/gen/api/control.gen #1
- internal/gen/api/control.gen (+8 files)
- internal/sending/coalesce (+25 files)
- internal/domain/billing/postpaid (+6 files)
- internal/gen/api/control.gen (+3 files) #1
- internal/api/rcs_carrier_test (+9 files)
- internal/sending/rcs_operator_choice_test (+16 files)
- internal/gen/api/control.gen (+20 files)
- internal/api/operator (+19 files)
- internal/api/channels (+21 files)
- internal/domain/compliance/regime (+7 files)
- internal/gen/api/control.gen (+1 files) #2
- cmd/operator-admin/rcs_connections (+10 files)
- internal/gen/api/control.gen (+1 files) #3
- internal/gen/api/control.gen #2
- internal/api/login_limit (+16 files)
- internal/gen/api/control.gen (+3 files) #2
- internal/gen/api/control.gen #3
- internal/gen/api/control.gen (+4 files) #1
- internal/gen/api/control.gen (+3 files) #3
- internal/connector/email (+5 files)
- internal/store/hotcache (+10 files)
- internal/store/verify (+10 files)
- internal/platform/config/config_test (+6 files)
- internal/gen/api/control.gen (+1 files) #4
- cmd/loadtest/refbench/main
- internal/connector/smpp_test (+9 files)
- internal/gen/api/control.gen #4
- internal/gen/api/control.gen (+5 files) #1
- internal/connector/rcs_trustsignal_test (+7 files)
- internal/connector/rcs_webhook_test (+9 files)
- .github/workflows/handoff
- internal/gen/api/control.gen #5
- internal/gen/api/control.gen (+5 files) #2
- internal/api/operator_sends (+1 files)
- db/migrations/00062_alerts_and_report_sends (+11 files)
- internal/gen/api/control.gen #6
- cmd/loadtest/main (+1 files)
- db/migrations/00008_compliance (+9 files)
- internal/webhook/webhook (+6 files)
- internal/gen/api/control.gen (+2 files) #1
- internal/api/operator_sends (+8 files)
- internal/domain/audience/content_test (+5 files)
- db/migrations/00010_audience (+6 files)
- internal/api/audience_test (+4 files)
- cmd/loadtest/smsc (+3 files)
- internal/gen/api/control.gen (+6 files)
- internal/connector/smpp (+4 files)
- db/migrations/00090_access_log_and_impersonation (+4 files)
- internal/api/postpaid_test (+1 files)
- internal/gen/api/control.gen (+2 files) #2
- internal/gen/api/control.gen (+4 files) #2
- internal/domain/messaging/gate_test (+6 files)
- internal/gen/api/control.gen (+1 files) #5
- internal/store/journeys (+5 files)
- internal/gen/api/control.gen (+2 files) #3
- db/migrations/00003_identity (+5 files)
- .github/workflows/claude
- internal/gen/api/control.gen (+2 files) #4
- internal/gen/api/control.gen (+1 files) #6
- internal/gen/api/control.gen #7
- internal/gen/api/control.gen #8
- internal/gen/api/control.gen (+4 files) #3
- internal/gen/api/control.gen (+1 files) #7
- .github/workflows/claude-code-review
- internal/gen/api/control.gen (+1 files) #8
- internal/api/whatsapp (+6 files)
- internal/gen/api/control.gen (+1 files) #9
- internal/gen/api/control.gen #9
- internal/gen/api/control.gen (+4 files) #4
- internal/store/wallet (+3 files)
- internal/gen/api/control.gen (+1 files) #10
- internal/sending/dnd (+3 files)
- cmd/gen-unimplemented/main (+1 files)
- internal/connector/rcs_airtel (+4 files)
- .github/workflows/deploy
- internal/connector/rcs_vi (+3 files)
- internal/gen/api/control.gen (+2 files) #5
- internal/connector/rcs_jio_test (+3 files)
- internal/gen/api/control.gen (+2 files) #6
- internal/api/limit_bounds_test (+7 files)
- internal/api/team_test (+3 files)
- internal/connector/rcs_trustsignal (+2 files)
- deploy/docker-compose.local
- internal/domain/rcs/content (+1 files)
- internal/gen/api/control.gen (+1 files) #11
- internal/gen/api/control.gen (+1 files) #12
- internal/gen/api/control.gen (+1 files) #13
- internal/gen/api/control.gen (+1 files) #14
- internal/gen/api/control.gen (+1 files) #15
- internal/gen/api/control.gen (+1 files) #16
- internal/gen/api/control.gen (+1 files) #17
- internal/gen/api/control.gen (+1 files) #18
- internal/gen/api/control.gen (+1 files) #19
- internal/gen/api/control.gen (+1 files) #20
- internal/gen/api/control.gen (+1 files) #21
- internal/api/rcs_carrier_test (+5 files)
- .github/workflows/handoff-sender
- internal/store/server_log (+4 files)
- internal/gen/api/control.gen #10
- internal/gen/api/control.gen (+2 files) #7
- internal/gen/api/control.gen (+1 files) #22
- internal/gen/api/control.gen #11
- internal/api/events_campaign_internal_test (+2 files)
- internal/gen/api/control.gen (+2 files) #8
- internal/gen/api/control.gen (+2 files) #9
- internal/gen/api/control.gen (+2 files) #10
- internal/gen/api/control.gen (+1 files) #23
- internal/gen/api/control.gen (+1 files) #24
- internal/gen/api/control.gen (+1 files) #25
- internal/gen/api/control.gen (+1 files) #26
- internal/gen/api/control.gen (+2 files) #11
- internal/gen/api/control.gen (+1 files) #27
- internal/gen/api/control.gen (+1 files) #28
- internal/gen/api/control.gen (+1 files) #29
- internal/gen/api/control.gen (+1 files) #30
- internal/gen/api/control.gen (+2 files) #12
- internal/gen/api/control.gen (+1 files) #31
- internal/gen/api/control.gen (+1 files) #32
- internal/gen/api/control.gen (+3 files) #4
- internal/gen/api/control.gen (+2 files) #13
- internal/gen/api/control.gen (+1 files) #33
- internal/gen/api/control.gen (+1 files) #34
- internal/gen/api/control.gen (+1 files) #35
- internal/gen/api/control.gen (+1 files) #36
- internal/gen/api/control.gen (+1 files) #37
- internal/gen/api/control.gen (+1 files) #38
- internal/gen/api/control.gen (+1 files) #39
- internal/gen/api/control.gen #12
- internal/gen/api/control.gen (+1 files) #40
- internal/gen/api/control.gen (+1 files) #41
- internal/gen/api/control.gen (+1 files) #42
- internal/gen/api/control.gen (+1 files) #43
- internal/gen/api/control.gen (+1 files) #44
- internal/gen/api/control.gen (+1 files) #45
- internal/gen/api/control.gen (+2 files) #14
- internal/api/operator (+2 files) #1
- internal/gen/api/control.gen (+1 files) #46
- internal/gen/api/control.gen (+1 files) #47
- internal/gen/api/control.gen (+1 files) #48
- internal/gen/api/control.gen (+1 files) #49
- internal/gen/api/control.gen (+1 files) #50
- internal/gen/api/control.gen (+1 files) #51
- internal/gen/api/control.gen (+1 files) #52
- internal/gen/api/control.gen (+1 files) #53
- internal/gen/api/control.gen (+1 files) #54
- internal/gen/api/control.gen (+1 files) #55
- internal/gen/api/control.gen (+1 files) #56
- internal/gen/api/control.gen (+1 files) #57
- cmd/operator-admin/main (+3 files)
- internal/api/abuse_guard_test (+2 files)
- internal/gen/api/control.gen (+1 files) #58
- internal/gen/api/control.gen (+1 files) #59
- internal/gen/api/control.gen (+2 files) #15
- internal/gen/api/control.gen (+1 files) #60
- internal/gen/api/control.gen (+1 files) #61
- internal/gen/api/control.gen (+1 files) #62
- internal/gen/api/control.gen (+1 files) #63
- internal/gen/api/control.gen (+1 files) #64
- internal/gen/api/control.gen (+2 files) #16
- internal/gen/api/control.gen (+2 files) #17
- internal/gen/api/control.gen (+2 files) #18
- internal/gen/api/control.gen (+1 files) #65
- internal/gen/api/control.gen (+1 files) #66
- internal/gen/api/control.gen (+1 files) #67
- internal/gen/api/control.gen (+1 files) #68
- internal/gen/api/control.gen (+1 files) #69
- internal/gen/api/control.gen (+1 files) #70
- internal/gen/api/control.gen (+1 files) #71
- internal/gen/api/control.gen (+1 files) #72
- internal/gen/api/control.gen (+1 files) #73
- internal/gen/api/control.gen (+1 files) #74
- internal/gen/api/control.gen (+1 files) #75
- internal/gen/api/control.gen (+1 files) #76
- internal/gen/api/control.gen (+1 files) #77
- internal/gen/api/control.gen (+1 files) #78
- internal/gen/api/control.gen (+1 files) #79
- internal/gen/api/control.gen (+1 files) #80
- internal/gen/api/control.gen (+1 files) #81
- internal/gen/api/control.gen (+1 files) #82
- internal/gen/api/control.gen (+1 files) #83
- internal/gen/api/control.gen (+1 files) #84
- internal/gen/api/control.gen (+1 files) #85
- internal/gen/api/control.gen (+1 files) #86
- internal/gen/api/control.gen (+2 files) #19
- internal/gen/api/control.gen (+2 files) #20
- internal/gen/api/control.gen (+1 files) #87
- internal/api/operator (+2 files) #2
- internal/gen/api/control.gen (+1 files) #88
- internal/gen/api/control.gen (+1 files) #89
- internal/connector/smpp_inbound_test (+4 files)
- db/migrations/00009_wallet (+2 files)
- db/migrations/00012_developer (+2 files)
- internal/gen/api/control.gen #13
- internal/gen/api/control.gen (+1 files) #90
- internal/gen/api/control.gen #14
- internal/gen/api/control.gen (+2 files) #21
- internal/gen/api/control.gen #15
- internal/connector/whatsapp
- internal/connector/rcs_google
- internal/sending/send_journal
- internal/gen/api/control.gen (+1 files) #91
- internal/gen/api/control.gen (+1 files) #92
- internal/gen/api/control.gen (+1 files) #93
- internal/gen/api/control.gen (+1 files) #94
- internal/gen/api/control.gen (+1 files) #95
- internal/gen/api/control.gen (+1 files) #96
- internal/gen/api/control.gen (+1 files) #97
- internal/gen/api/control.gen (+1 files) #98
- internal/gen/api/control.gen (+1 files) #99
- internal/gen/api/control.gen (+1 files) #100
- internal/gen/api/control.gen (+2 files) #22
- internal/gen/api/control.gen #16
- internal/gen/api/control.gen (+1 files) #101
- scripts/field-coverage
- internal/gen/api/control.gen #17
- internal/gen/api/control.gen (+1 files) #102
- internal/gen/api/control.gen (+1 files) #103
- internal/gen/api/control.gen (+1 files) #104
- internal/gen/api/control.gen #18
- internal/gen/api/control.gen #19
- internal/gen/api/control.gen #20
- scripts/gen-api-reference
- internal/platform/resilience/resilience_test (+2 files)
- internal/store/server_log
- internal/domain/compliance/regime_test (+1 files)
- internal/domain/whatsapp/definition (+2 files)
- internal/platform/s3put/s3put (+1 files)
- internal/gen/api/control.gen (+2 files) #23
- internal/connector/domain_check (+1 files)
- internal/gen/api/control.gen (+2 files) #24
- internal/connector/rcs_jio
- deploy/docker-compose #1
- internal/domain/billing/segments_test (+2 files)
- internal/domain/verify/verify_test (+1 files)
- internal/sending/receipt_log
- scripts/enum-check
- internal/gen/api/control.gen (+1 files) #105
- internal/gen/api/control.gen #21
- internal/gen/api/control.gen #22
- internal/gen/api/control.gen #23
- internal/gen/api/control.gen (+1 files) #106
- internal/gen/api/control.gen (+1 files) #107
- internal/gen/api/control.gen #24
- internal/gen/api/control.gen #25
- internal/gen/api/control.gen (+1 files) #108
- internal/gen/api/control.gen #26
- internal/gen/api/control.gen #27
- internal/gen/api/control.gen #28
- internal/gen/api/control.gen #29
- internal/gen/api/control.gen #30
- deploy/docker-compose #2
- internal/domain/failures/failures
- internal/sending/cap_cut_test (+1 files)
- internal/api/exports (+1 files)
- internal/gen/api/control.gen (+1 files) #109
- internal/gen/api/control.gen (+2 files) #25
- internal/gen/api/control.gen (+2 files) #26
- internal/gen/api/control.gen (+2 files) #27
- internal/gen/api/control.gen (+2 files) #28
- internal/api/route_update_test (+1 files)
- internal/gen/api/control.gen (+1 files) #110
- internal/gen/api/control.gen (+1 files) #111
- internal/gen/api/control.gen (+1 files) #112
- db/migrations/00070_short_links (+1 files)
- deploy/docker-compose #3
- internal/domain/rcs/brand (+1 files)
- oapi-codegen
- internal/gen/api/control.gen (+1 files) #113
- internal/gen/api/control.gen (+1 files) #114
- internal/gen/api/control.gen #31
- internal/gen/api/control.gen #32
- internal/gen/api/control.gen (+1 files) #115
- internal/gen/api/control.gen (+1 files) #116
- internal/api/client_info (+2 files)
- internal/gen/api/control.gen #33
- internal/gen/api/control.gen (+1 files) #117
- internal/gen/api/control.gen (+1 files) #118
- internal/gen/api/control.gen (+1 files) #119
- internal/gen/api/control.gen #34
- internal/gen/api/control.gen (+1 files) #120
- internal/gen/api/control.gen #35
- internal/gen/api/control.gen (+1 files) #121
- internal/gen/api/control.gen (+1 files) #122
- internal/gen/api/control.gen (+1 files) #123
- internal/gen/api/control.gen (+1 files) #124
- internal/gen/api/control.gen #36
- internal/gen/api/control.gen #37
- internal/gen/api/control.gen #38
- internal/gen/api/control.gen #39
- internal/gen/api/control.gen #40
- internal/gen/api/control.gen (+1 files) #125
- internal/gen/api/control.gen (+1 files) #126
- internal/gen/api/control.gen #41
- internal/gen/api/control.gen (+1 files) #127
- internal/gen/api/control.gen (+1 files) #128
- internal/gen/api/control.gen #42
- internal/gen/api/control.gen (+1 files) #129
- internal/gen/api/control.gen (+1 files) #130
- internal/gen/api/control.gen (+1 files) #131
- internal/gen/api/control.gen #43
- internal/gen/api/control.gen (+1 files) #132
- internal/gen/api/control.gen (+2 files) #29
- internal/gen/api/control.gen (+1 files) #133
- internal/gen/api/control.gen (+1 files) #134
- internal/gen/api/control.gen (+1 files) #135
- internal/gen/api/control.gen (+2 files) #30
- internal/gen/api/control.gen (+1 files) #136
- internal/gen/api/control.gen (+1 files) #137
- internal/gen/api/control.gen (+1 files) #138
- internal/gen/api/control.gen #44
- internal/gen/api/control.gen (+1 files) #139
- internal/gen/api/control.gen (+1 files) #140
- internal/gen/api/control.gen #45
- internal/gen/api/control.gen (+1 files) #141
- internal/gen/api/control.gen #46
- internal/gen/api/control.gen #47
- internal/gen/api/control.gen (+1 files) #142
- internal/gen/api/control.gen (+1 files) #143
- internal/gen/api/control.gen (+1 files) #144
- internal/gen/api/control.gen (+2 files) #31
- internal/gen/api/control.gen (+1 files) #145
- internal/gen/api/control.gen (+1 files) #146
- internal/gen/api/control.gen #48
- internal/gen/api/control.gen (+1 files) #147
- internal/gen/api/control.gen #49
- internal/gen/api/control.gen #50
- internal/gen/api/control.gen #51
- internal/gen/api/control.gen (+1 files) #148
- internal/gen/api/control.gen #52
- internal/api/connection_protocol (+3 files)
- internal/sending/send_journal_internal_test (+2 files)
- internal/gen/api/control.gen (+1 files) #149
- internal/gen/api/control.gen (+1 files) #150
- internal/gen/api/control.gen (+1 files) #151
- internal/gen/api/control.gen (+1 files) #152
- internal/gen/api/control.gen #53
- internal/gen/api/control.gen #54
- db/migrations/00014_support_inbox
- db/migrations/00045_rcs_agents (+1 files)
- deploy/docker-compose #4
- internal/platform/secrets/secrets_test (+2 files)
- internal/mailer/mailer (+1 files)
- internal/store/analytics_detail
- scripts/rcs-stubs/airtel
- internal/gen/api/control.gen (+1 files) #153
- internal/sending/campaign (+1 files)
- internal/gen/api/control.gen (+1 files) #154
- internal/gen/api/control.gen (+1 files) #155
- internal/gen/api/control.gen (+1 files) #156
- internal/gen/api/control.gen (+1 files) #157
- internal/gen/api/control.gen (+1 files) #158
- internal/gen/api/control.gen (+1 files) #159
- internal/gen/api/control.gen (+1 files) #160
- internal/gen/api/control.gen (+1 files) #161
- internal/gen/api/control.gen (+1 files) #162
- internal/gen/api/control.gen (+1 files) #163
- internal/gen/api/control.gen (+1 files) #164
- internal/gen/api/control.gen (+1 files) #165
- internal/gen/api/control.gen (+1 files) #166
- internal/gen/api/control.gen (+1 files) #167
- internal/gen/api/control.gen (+1 files) #168
- internal/gen/api/control.gen (+1 files) #169
- internal/gen/api/control.gen (+1 files) #170
- internal/gen/api/control.gen (+1 files) #171
- internal/gen/api/control.gen (+1 files) #172
- internal/gen/api/control.gen (+1 files) #173
- internal/gen/api/control.gen (+1 files) #174
- internal/gen/api/control.gen (+1 files) #175
- internal/gen/api/control.gen (+1 files) #176
- internal/gen/api/control.gen (+1 files) #177
- internal/gen/api/control.gen (+1 files) #178
- internal/gen/api/control.gen (+1 files) #179
- internal/gen/api/control.gen (+1 files) #180
- internal/gen/api/control.gen (+1 files) #181
- internal/gen/api/control.gen (+1 files) #182
- internal/gen/api/control.gen (+1 files) #183
- internal/gen/api/control.gen (+1 files) #184
- internal/gen/api/control.gen (+1 files) #185
- internal/gen/api/control.gen (+1 files) #186
- internal/gen/api/control.gen (+1 files) #187
- internal/gen/api/control.gen (+1 files) #188
- internal/gen/api/control.gen (+1 files) #189
- internal/gen/api/control.gen (+1 files) #190
- internal/gen/api/control.gen (+1 files) #191
- internal/gen/api/control.gen (+1 files) #192
- internal/gen/api/control.gen (+1 files) #193
- internal/gen/api/control.gen #55
- internal/gen/api/control.gen (+1 files) #194
- internal/gen/api/control.gen (+1 files) #195
- internal/gen/api/control.gen (+1 files) #196
- internal/gen/api/control.gen (+1 files) #197
- internal/gen/api/control.gen (+1 files) #198
- internal/gen/api/control.gen (+1 files) #199
- internal/gen/api/control.gen (+1 files) #200
- internal/gen/api/control.gen (+1 files) #201
- internal/gen/api/control.gen (+1 files) #202
- internal/gen/api/control.gen #56
- internal/gen/api/control.gen #57
- internal/gen/api/control.gen (+1 files) #203
- internal/gen/api/control.gen (+1 files) #204
- internal/gen/api/control.gen (+1 files) #205
- internal/gen/api/control.gen (+1 files) #206
- internal/gen/api/control.gen (+1 files) #207
- internal/gen/api/control.gen (+1 files) #208
- internal/gen/api/control.gen (+1 files) #209
- internal/gen/api/control.gen (+1 files) #210
- internal/gen/api/control.gen (+1 files) #211
- internal/gen/api/control.gen (+1 files) #212
- internal/gen/api/control.gen (+1 files) #213
- internal/gen/api/control.gen (+1 files) #214
- internal/gen/api/control.gen (+1 files) #215
- internal/gen/api/control.gen (+1 files) #216
- internal/gen/api/control.gen (+1 files) #217
- internal/gen/api/control.gen #58
- internal/gen/api/control.gen (+1 files) #218
- internal/api/media (+1 files)
- internal/gen/api/control.gen (+1 files) #219
- internal/gen/api/control.gen (+1 files) #220
- internal/gen/api/control.gen (+1 files) #221
- internal/gen/api/control.gen (+1 files) #222
- internal/gen/api/control.gen (+1 files) #223
- internal/gen/api/control.gen (+1 files) #224
- internal/gen/api/control.gen (+1 files) #225
- cmd/loadtest/api_latency (+1 files)
- db/migrations/00056_postpaid_credit_on_account
- deploy/docker-compose #5
- deploy/docker-compose #6
- scripts/rcs-stubs/airtel (+1 files)
- internal/domain/failures/failures_test
- scripts/local-stack
- scripts/rcs-stubs/vi
- internal/gen/api/control.gen #59
- internal/gen/api/control.gen #60
- internal/gen/api/control.gen #61
- internal/gen/api/control.gen #62
- internal/gen/api/control.gen #63
- internal/gen/api/control.gen #64
- internal/gen/api/control.gen #65
- internal/gen/api/control.gen #66
- internal/gen/api/control.gen #67
- internal/gen/api/control.gen #68
- internal/gen/api/control.gen #69
- internal/gen/api/control.gen #70
- internal/gen/api/control.gen #71
- internal/gen/api/control.gen #72
- internal/gen/api/control.gen #73
- internal/gen/api/control.gen #74
- internal/gen/api/control.gen #75
- internal/gen/api/control.gen #76
- internal/gen/api/control.gen #77
- internal/gen/api/control.gen #78
- internal/gen/api/control.gen #79
- internal/gen/api/control.gen #80
- internal/api/description_test (+2 files)
- internal/gen/api/control.gen #81
- internal/gen/api/control.gen #82
- internal/gen/api/control.gen #83
- internal/gen/api/control.gen #84
- internal/gen/api/control.gen #85
- internal/gen/api/control.gen #86
- internal/gen/api/control.gen #87
- internal/gen/api/control.gen #88
- internal/gen/api/control.gen #89
- internal/gen/api/control.gen #90
- internal/gen/api/control.gen #91
- internal/gen/api/control.gen #92
- internal/gen/api/control.gen #93
- internal/gen/api/control.gen #94
- internal/gen/api/control.gen #95
- internal/gen/api/control.gen #96
- internal/gen/api/control.gen #97
- internal/gen/api/control.gen #98
- internal/gen/api/control.gen #99
- internal/domain/billing/gateway
- deploy/docker-compose #7
- deploy/docker-compose #8
- internal/connector/rcs_template (+2 files)
- internal/gen/api/control.gen (+1 files) #226
- db/migrations/00015_verify
- deploy/docker-compose #9
- internal/gen/api/control.gen #100
- internal/gen/api/control.gen #101
- internal/gen/api/control.gen #102
- internal/gen/api/control.gen #103
- internal/gen/api/control.gen #104
- internal/gen/api/control.gen #105
- internal/gen/api/control.gen #106
- internal/gen/api/control.gen #107
- internal/gen/api/control.gen #108
- internal/gen/api/control.gen #109
- internal/gen/api/control.gen #110
- internal/gen/api/control.gen #111
- internal/gen/api/control.gen #112
- internal/gen/api/control.gen #113
- internal/gen/api/control.gen #114
- internal/gen/api/control.gen #115
- internal/gen/api/control.gen #116
- internal/gen/api/control.gen #117
- internal/gen/api/control.gen #118
- internal/gen/api/control.gen #119
- internal/gen/api/control.gen #120
- internal/gen/api/control.gen #121
- internal/gen/api/control.gen #122
- internal/gen/api/control.gen #123
- internal/gen/api/control.gen #124
- internal/gen/api/control.gen #125
- internal/gen/api/control.gen #126
- internal/gen/api/control.gen #127
- internal/gen/api/control.gen #128
- internal/gen/api/control.gen #129
- db/migrations/00075_chatbots
- deploy/docker-compose #10
- internal/domain/compliance/approved_links (+1 files)
- internal/domain/messaging/receipt_class_test (+2 files)
- internal/domain/messaging/state_test (+1 files)
- scripts/audit-role-access
- scripts/chaos-check
- internal/api/email (+1 files)
- internal/gen/api/control.gen #130
- db/clickhouse/001_messages
- internal/domain/auth/credentials_test (+1 files)
- scripts/demo-setup
- internal/gen/api/control.gen #131
- internal/gen/api/control.gen #132
- db/clickhouse/011_campaign_counts_and_refs
- db/migrations/00053_rcs_connections
- db/migrations/00081_failure_reasons
- deploy/relay-backup
- internal/store/compliance (+1 files)
- scripts/e2e-check
- internal/api/errors #1
- internal/api/errors #2
- internal/connector/rcs_airtel
- db/clickhouse/009_email_events
- db/clickhouse/012_server_log
- db/migrations/00039_operator_connections
- deploy/local/pg-init
- scripts/remote-test
- scripts/tunnel
- go

## God Nodes (most connected - your core abstractions)
1. `Server` - 563 edges
2. `Identity` - 350 edges
3. `newHarness()` - 320 edges
4. `ServerInterface` - 275 edges
5. `HandlerWithOptions()` - 275 edges
6. `ServerInterfaceWrapper` - 272 edges
7. `StrictServerInterface` - 271 edges
8. `strictHandler` - 271 edges
9. `errNotImplemented()` - 269 edges
10. `Unimplemented` - 268 edges

## Surprising Connections (you probably didn't know these)
- `TestCreateRefusesACategoryTheChannelDoesNotDeclare()` --calls--> `create()`  [INFERRED]
  internal/api/template_edit_delete_test.go → cmd/operator-admin/main.go
- `TestWhatsAppTemplatesFollowMeta()` --calls--> `create()`  [INFERRED]
  internal/api/whatsapp_test.go → cmd/operator-admin/main.go
- `liveCampaignNotifier` --references--> `Server`  [EXTRACTED]
  cmd/control-api/main.go → internal/api/server.go
- `run()` --calls--> `ChannelConfigKeyNames()`  [EXTRACTED]
  cmd/control-api/main.go → internal/api/channels.go
- `run()` --calls--> `NewMetrics()`  [EXTRACTED]
  cmd/control-api/main.go → internal/api/observability.go

## Import Cycles
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/client_ip_trust_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/operator_allowlist_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/rcs_connection_settings_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/rcs_connections_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/route_guard_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/server_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/testsupport_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/abuse_guard_test.go -> internal/api/wallet_test.go -> internal/api/abuse_guard_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/operator_allowlist_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/rcs_connection_settings_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/rcs_connections_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/route_guard_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/server_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/testsupport_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/client_ip_trust_test.go -> internal/api/wallet_test.go -> internal/api/client_ip_trust_test.go`
- 2-file cycle: `internal/api/operator_allowlist_test.go -> internal/api/rcs_connection_settings_test.go -> internal/api/operator_allowlist_test.go`
- 2-file cycle: `internal/api/operator_allowlist_test.go -> internal/api/rcs_connections_test.go -> internal/api/operator_allowlist_test.go`
- 2-file cycle: `internal/api/operator_allowlist_test.go -> internal/api/route_guard_test.go -> internal/api/operator_allowlist_test.go`
- 2-file cycle: `internal/api/operator_allowlist_test.go -> internal/api/server_test.go -> internal/api/operator_allowlist_test.go`
- 2-file cycle: `internal/api/operator_allowlist_test.go -> internal/api/testsupport_test.go -> internal/api/operator_allowlist_test.go`

## Communities (603 total, 182 thin omitted)

### Community 0 - "internal/api/operator_sends_test (+413 files)"
Cohesion: 0.14
Nodes (42): bodyKeysContextKey, bodyValuesContextKey, brandingBody, callerFields, callerKey, capabilityReport, channelFeatures, chatbotView (+34 more)

### Community 1 - "internal/store/audience (+63 files)"
Cohesion: 0.02
Nodes (317): dropTenant(), loadContacts(), alwaysSend(), list(), setEnabled(), checkBranding(), noteCaller(), noteInternalError() (+309 more)

### Community 2 - "internal/api/verify_template_match_test (+100 files)"
Cohesion: 0.01
Nodes (314): campaignBody, googleRBMStub, verifyServiceRead, TestTheRateLimitShownIsTheConfiguredOne(), TestAnIssuedTokenIsNotLoggedWhenMailIsReallySent(), TestADisabledAlertNeverEmails(), TestALowBalanceAlertEmailsOncePerBreach(), TestAScheduledReportIsEmailedWhenDueAndItsHistoryIsReal() (+306 more)

### Community 3 - "internal/api/account_test (+62 files)"
Cohesion: 0.01
Nodes (240): TestLogsAreKeptOneYearAndNoLonger(), TestSignInsAndRefusalsAreRecorded(), currentTOTP(), TestChangePasswordRejectsShortPasswordsAndAnonymousCallers(), TestChangePasswordRequiresTheCurrentPassword(), TestDevTOTPBypassOnlyUnlocksTheDevSecret(), TestDisableMfaRequiresAValidCode(), TestEmailVerificationRejectsUnknownAndBlankTokens() (+232 more)

### Community 4 - "internal/gen/api/control.gen (+1 files) #1"
Cohesion: 0.01
Nodes (141): AddPaymentMethodJSONBody, AddSuppressionsJSONBody, AnalyticsBucket, AnalyticsLatency, AnalyticsSummary, AuditAction, AuditLogEntry, AuditLogPage (+133 more)

### Community 5 - "internal/sending/campaign_rcs_test (+60 files)"
Cohesion: 0.02
Nodes (90): AuthSession, chatbotBody, tenantSuggestion, liveCampaignNotifier, importSummaryResponse(), dripBody(), clientInfoFrom(), artworkExtension() (+82 more)

### Community 6 - "internal/api/testsupport_test (+59 files)"
Cohesion: 0.03
Nodes (27): account, agentBody, capabilityRow, funnelView, harness, journeyRig, loggedFailure, loggedMessage (+19 more)

### Community 7 - "internal/sending/coalesce (+38 files)"
Cohesion: 0.03
Nodes (90): linkBody, Connector, LateSubmit, Receipt, Registry, skippedByName(), buildLink(), checkDestination() (+82 more)

### Community 8 - "internal/store/messages (+38 files)"
Cohesion: 0.03
Nodes (103): billedMessage, invoiceKey, MessageTimelineStep, main(), relabel(), run(), carriedChannel(), failureContext() (+95 more)

### Community 9 - "internal/store/analytics (+48 files)"
Cohesion: 0.02
Nodes (106): alertCheck, chatbotOut, CreateCampaignJSONBody, Error, Incident, linkOut, Metrics, MfaChallenge (+98 more)

### Community 10 - "internal/sending/link_variable_test (+26 files)"
Cohesion: 0.02
Nodes (125): TestADripCampaignSendsInstalmentsUntilTheListIsDone(), TestADripCampaignThatEndsOnAnInstalmentBoundaryFinishes(), TestADripCampaignThatFitsInOneInstalmentJustSends(), TestAPausedDripCampaignDoesNotSendTheNextInstalment(), TestACampaignWithNoHaltStillCompletesNormally(), TestACancelledCampaignDispatchesNobodyAndIsNeverLandedAsSent(), TestAPausedCampaignDispatchesNobodyAndStaysPaused(), TestResumingDispatchesOnlyTheRecipientsAfterTheCursor() (+117 more)

### Community 11 - "internal/api/links (+22 files)"
Cohesion: 0.05
Nodes (35): abuseKey(), credentialOf(), refuseAbuse(), bodyLimitFor(), humanBytes(), isBodyTooLarge(), limitBody(), writeTooLarge() (+27 more)

### Community 12 - "internal/api/developer (+31 files)"
Cohesion: 0.06
Nodes (23): ApiKeyStatus, healthResponse, validateConnectionShape(), toAPIKey(), toWebhook(), enumMessage(), oneOf(), canManageSettings() (+15 more)

### Community 13 - "internal/gen/api/control.gen #1"
Cohesion: 0.03
Nodes (38): AddSuppressions200JSONResponse, DeleteBranding204Response, DeleteBranding403JSONResponse, DeleteReportS3204Response, DeleteReportS3403JSONResponse, ExportOperatorMessages401JSONResponse, ExportOperatorMessages422JSONResponse, GetBranding200JSONResponse (+30 more)

### Community 14 - "internal/gen/api/control.gen (+8 files)"
Cohesion: 0.03
Nodes (60): AutoRechargeConfig, Campaign, CampaignEstimate, CampaignPage, CampaignStatus, ChannelId, CurrencyCode, EstimateCostJSONBody (+52 more)

### Community 15 - "internal/sending/coalesce (+25 files)"
Cohesion: 0.03
Nodes (34): ConnectionHealth, ConnectionHealthStatus, ConnectionTestResult, atoiOr(), envOr(), main(), presentKeys(), run() (+26 more)

### Community 16 - "internal/domain/billing/postpaid (+6 files)"
Cohesion: 0.06
Nodes (59): AccountInvoice, AccountInvoiceStatus, CreditTenantWallet201JSONResponse, CreditTenantWallet401JSONResponse, CreditTenantWallet403JSONResponse, CreditTenantWallet404JSONResponse, CreditTenantWallet409JSONResponse, CreditTenantWallet422JSONResponse (+51 more)

### Community 17 - "internal/gen/api/control.gen (+3 files) #1"
Cohesion: 0.04
Nodes (19): ApprovalQueueTemplateItem_Category, CreateRateOverrideJSONBody_Category, CreateTemplateJSONBody_Category, EstimateCostJSONBody_Category, EstimateCostJSONBody_Fallback_Category, PricingRate_Category, RateCardRow_Category, RateOverrideRow_Category (+11 more)

### Community 18 - "internal/api/rcs_carrier_test (+9 files)"
Cohesion: 0.03
Nodes (70): errCarrier, carrierIdentity(), TestAnInboundEventReachesOnlyTheTenantWhoseAgentItNames(), TestASendResolvesTheSendersOwnAgent(), TestATenantWithAnAgentNeverFallsBackToTheSharedOne(), TestTwoTenantsCannotShareOneCarrierAgentID(), TestACapabilityCheckForAnotherTenantsAgentIsNotFound(), TestACapabilityCheckThatNamesNoAgentIsRefused() (+62 more)

### Community 19 - "internal/sending/rcs_operator_choice_test (+16 files)"
Cohesion: 0.04
Nodes (17): stubCarrier, stubRCSCarrier, countingConnector, outcome, RCSCapability, recordingGateway, Submission, TemplateVariable (+9 more)

### Community 20 - "internal/gen/api/control.gen (+20 files)"
Cohesion: 0.05
Nodes (52): SendMessage202JSONResponse, SendMessage401JSONResponse, SendMessage403JSONResponse, SendMessage422JSONResponse, SendMessage429JSONResponse, sendCap(), keyEnvironment(), scopesFrom() (+44 more)

### Community 21 - "internal/api/operator (+19 files)"
Cohesion: 0.08
Nodes (18): rangeSince(), mergeProtocol(), intOrDefault(), parsePathID(), errDependencyUnmet(), textOrEmpty(), decisionDetail(), operatorFrom() (+10 more)

### Community 22 - "internal/api/channels (+21 files)"
Cohesion: 0.05
Nodes (6): Server, PaymentGateway, isFixtureAddress(), HashToken(), NewRecoveryCodes(), VerifyTOTPWithDevBypass()

### Community 23 - "internal/domain/compliance/regime (+7 files)"
Cohesion: 0.07
Nodes (20): FieldSpec, FieldType, india, Option, Regime, RegistrationObject, stub, Tier (+12 more)

### Community 24 - "internal/gen/api/control.gen (+1 files) #2"
Cohesion: 0.06
Nodes (28): CheckRcsCapabilitiesJSONBody, CreateVerificationJSONRequestBody, CreateVerificationRequestObject, CreateVerificationResponseObject, ListCampaignMessagesParams, ListCampaignMessagesRequestObject, ListCampaignMessagesResponseObject, NewConversationReplyRequest (+20 more)

### Community 25 - "cmd/operator-admin/rcs_connections (+10 files)"
Cohesion: 0.07
Nodes (36): RCSSecrets, addRCSConnection(), ask(), askSecret(), changeJioAssistant(), flagValue(), jioAssistants(), listRCSConnections() (+28 more)

### Community 26 - "internal/gen/api/control.gen (+1 files) #3"
Cohesion: 0.06
Nodes (20): ExportAccountInvoices200TextcsvResponse, ExportAccountInvoices401JSONResponse, ExportAccountInvoices422JSONResponse, ExportAccountInvoicesParams, ExportAccountInvoicesParamsStatus, ExportAccountInvoicesRequestObject, ExportAccountInvoicesResponseObject, ExportAuditLog200TextcsvResponse (+12 more)

### Community 27 - "internal/gen/api/control.gen #2"
Cohesion: 0.06
Nodes (13): ApprovalQueueTemplateItem_RcsContent, CreateTemplateJSONBody_RcsContent, RcsCardContent, RcsCardContentKind, RcsCardContentOrientation, RcsCardContentThumbnailAlignment, RcsCarouselContent, RcsCarouselContentCardWidth (+5 more)

### Community 28 - "internal/api/login_limit (+16 files)"
Cohesion: 0.07
Nodes (26): cachedEndpoints, LoginLimits, webhookPool, humanWait(), toWebhookEvent(), failureDetail(), DefaultLoginLimits(), loginKey() (+18 more)

### Community 29 - "internal/gen/api/control.gen (+3 files) #2"
Cohesion: 0.06
Nodes (19): ConfirmPublicUnsubscribe200JSONResponse, ConfirmPublicUnsubscribe404JSONResponse, ConfirmPublicUnsubscribeRequestObject, ConfirmPublicUnsubscribeResponseObject, GetPublicUnsubscribe200JSONResponse, GetPublicUnsubscribe404JSONResponse, GetPublicUnsubscribeRequestObject, GetPublicUnsubscribeResponseObject (+11 more)

### Community 30 - "internal/gen/api/control.gen #3"
Cohesion: 0.06
Nodes (15): RcsCreateCalendarEventSuggestion, RcsCreateCalendarEventSuggestionType, RcsDialSuggestion, RcsDialSuggestionType, RcsOpenUrlSuggestion, RcsOpenUrlSuggestionApplication, RcsOpenUrlSuggestionType, RcsOpenUrlSuggestionWebviewViewMode (+7 more)

### Community 31 - "internal/gen/api/control.gen (+4 files) #1"
Cohesion: 0.10
Nodes (7): GetWebhookEndpointRequestObject, GetWebhookEndpointResponseObject, UnarchiveJourneyRequestObject, UnarchiveJourneyResponseObject, enabledFromBody(), devRequest(), linkBase()

### Community 32 - "internal/gen/api/control.gen (+3 files) #3"
Cohesion: 0.06
Nodes (27): Analytics, AnalyticsDeliverabilityRow, BindType, CarrierId, ComplianceStanding, Connection, ConnectionCreate, ConnectionPage (+19 more)

### Community 33 - "internal/connector/email (+5 files)"
Cohesion: 0.07
Nodes (21): emailHealth, EmailIdentity, EmailIdentitySigningKeyLength, EmailIdentityStatus, EmailReputationFinding, operatorEmail, EmailEvent, EmailIdentityState (+13 more)

### Community 34 - "internal/store/hotcache (+10 files)"
Cohesion: 0.08
Nodes (32): frequencyCapBody, channelNames(), capBody(), validateFrequencyCap(), ipAllowlistKey(), CachedTenantChannels(), ChannelEnabledByDefault(), TenantChannels() (+24 more)

### Community 35 - "internal/store/verify (+10 files)"
Cohesion: 0.07
Nodes (29): RegisterTemplateWithCarrier200JSONResponse, RegisterTemplateWithCarrier422JSONResponse, VerifyServiceStatus, unknownUseCase(), airtelUseCase(), capitalise(), carrierRegistrationBody(), isCarrierTemplateValidation() (+21 more)

### Community 36 - "internal/platform/config/config_test (+6 files)"
Cohesion: 0.10
Nodes (35): AbuseLimits, ipAllowlist, main(), run(), Config, TestACarrierWebhookIgnoresASpoofedAddress(), TestTheOperatorConsoleIgnoresASpoofedAddress(), ParseIPAllowlist() (+27 more)

### Community 37 - "internal/gen/api/control.gen (+1 files) #4"
Cohesion: 0.05
Nodes (16): CloseConversation200JSONResponse, CloseConversation401JSONResponse, CloseConversation404JSONResponse, conversationResponse, GetConversation200JSONResponse, GetConversation401JSONResponse, GetConversation404JSONResponse, ListConversations200JSONResponse (+8 more)

### Community 38 - "cmd/loadtest/refbench/main"
Cohesion: 0.09
Nodes (14): clickhouseConn(), main(), newRef(), pct(), randomInt(), readEnv(), sampleContainer(), chStore (+6 more)

### Community 39 - "internal/connector/smpp_test (+9 files)"
Cohesion: 0.10
Nodes (32): main(), fakeSMSC, SMPPProtocol, SMPPRouter, TestAChannelIsLiveOnlyWithARealConnector(), NewSandbox(), TestTakingOneReportLeavesTheOthersQueued(), TestAConfiguredDeploymentNeverUsesTheSandbox() (+24 more)

### Community 40 - "internal/gen/api/control.gen #4"
Cohesion: 0.07
Nodes (10): ApprovalQueueTemplateItem_WaContent, CreateTemplateJSONBody_WaContent, Template_WaContent, WaButtonContent, WaButtonContentKind, WaContent, WaListContent, WaListContentKind (+2 more)

### Community 41 - "internal/gen/api/control.gen (+5 files) #1"
Cohesion: 0.07
Nodes (28): CapabilitiesResponse, CapabilityMode, ChannelCapability, EmailDnsRecord, EmailDnsRecordRecordType, EmailDnsRecordStatus, EmailDnsRecordType, OperatorChannel (+20 more)

### Community 42 - "internal/connector/rcs_trustsignal_test (+7 files)"
Cohesion: 0.05
Nodes (24): cappedBuffer, customerEndpoint, fakeS3, heldResponse, receivedHook, syncBuffer, fakeGoogle, fakeTrustsignal (+16 more)

### Community 43 - "internal/connector/rcs_webhook_test (+9 files)"
Cohesion: 0.06
Nodes (40): GoogleWebhookVerification, RCSEvent, RCSEventKind, rcsStat(), airtelErrorCode(), airtelSendErrorCode(), TestEveryDocumentedAirtelSendFailureHasItsOwnCode(), ParseGoogleWebhook() (+32 more)

### Community 44 - ".github/workflows/handoff"
Cohesion: 0.05
Nodes (40): concurrency, cancel-in-progress, group, env, CHECKOUT_SOURCE_REPO, GH_TOKEN, HANDOFF, SOURCE_CHECKOUT_LINK (+32 more)

### Community 45 - "internal/gen/api/control.gen #5"
Cohesion: 0.07
Nodes (16): ApprovalQueueAgentItem, ApprovalQueueAgentItemItemType, ApprovalQueueItem, ApprovalQueuePage, ApprovalQueueRegistrationItem, ApprovalQueueRegistrationItemItemType, ApprovalQueueSenderItem, ApprovalQueueSenderItemItemType (+8 more)

### Community 46 - "internal/gen/api/control.gen (+5 files) #2"
Cohesion: 0.08
Nodes (32): AbuseQueuePage, ApprovalStatus, ConsentState, Contact, ContactPage, CountryCode, CreateRateOverrideJSONBody, CreateRegistrationJSONBody (+24 more)

### Community 47 - "internal/api/operator_sends (+1 files)"
Cohesion: 0.08
Nodes (33): campaignProgress, channelTotals, messageTotals, operatorJourney, operatorSentBy, tenantTotals, authorOf(), deref() (+25 more)

### Community 48 - "db/migrations/00062_alerts_and_report_sends (+11 files)"
Cohesion: 0.07
Nodes (25): tenants, scheduled_reports, scheduled_reports_tenant, tenant_settings, alert_rules, tenant_send_usage, alert_state, report_sends (+17 more)

### Community 49 - "internal/gen/api/control.gen #6"
Cohesion: 0.08
Nodes (12): CreateJourneyJSONBody, JourneyStep, JourneyStepSend, JourneyStepSendType, JourneyStepWait, JourneyStepWaitType, JourneyTrigger, JourneyTriggerListEntry (+4 more)

### Community 50 - "cmd/loadtest/main (+1 files)"
Cohesion: 0.13
Nodes (30): apiErrors(), balance(), checkLocal(), main(), measure(), mebibytes(), merges(), newClickHouse() (+22 more)

### Community 51 - "db/migrations/00008_compliance (+9 files)"
Cohesion: 0.07
Nodes (21): registrations, sender_ids, templates, templates_sender, campaigns, campaigns_page, campaigns_retry_of, sender_dns_records (+13 more)

### Community 52 - "internal/webhook/webhook (+6 files)"
Cohesion: 0.09
Nodes (30): TestAnAirtelFailureIsExplainedByItsOwnCode(), TestAVideoconReceiptIsExplainedByItsOwnCode(), checkIntegrationHeaders(), eventName(), flatten(), decode(), TestAnEventWithNoPhoneIsAboutTheMessage(), TestCleverTapShape() (+22 more)

### Community 53 - "internal/gen/api/control.gen (+2 files) #1"
Cohesion: 0.09
Nodes (12): CreateContactList201JSONResponse, CreateContactList401JSONResponse, CreateContactList422JSONResponse, CreateContactListJSONRequestBody, CreateContactListRequestObject, CreateContactListResponseObject, GetContactList200JSONResponse, GetContactList401JSONResponse (+4 more)

### Community 54 - "internal/api/operator_sends (+8 files)"
Cohesion: 0.14
Nodes (12): channelIDs(), dictionaryPage(), pageOf(), enumParam(), messageFilterFrom(), pageParams(), sendFilterFrom(), timeRange() (+4 more)

### Community 55 - "internal/domain/audience/content_test (+5 files)"
Cohesion: 0.08
Nodes (34): Personalised, Segment, errorMessage(), linkTemplates(), scheduledCampaign(), TestACampaignLinkAndItsTemplateGoTogether(), TestACampaignLinkIsRefusedInTheWordsOfPostLinks(), TestARetryKeepsItsParentsLink() (+26 more)

### Community 56 - "db/migrations/00010_audience (+6 files)"
Cohesion: 0.09
Nodes (26): contact_list_members, contact_list_members_contact, contact_lists, contacts, contacts_page, idempotency_keys, suppressions, suppressions_page (+18 more)

### Community 57 - "internal/api/audience_test (+4 files)"
Cohesion: 0.15
Nodes (31): contactBody, ContactList, ContactListPage, contactPageBody, estimateBody, ImportSummary, createList(), fetchList() (+23 more)

### Community 58 - "cmd/loadtest/smsc (+3 files)"
Cohesion: 0.12
Nodes (7): fakeTrustsignalAPI, operatorSMSC, startOperator(), pendingSubmit, startOperatorSMSC(), operator, session

### Community 59 - "internal/gen/api/control.gen (+6 files)"
Cohesion: 0.09
Nodes (16): bytesReader, UploadMedia201JSONResponse, UploadMedia413JSONResponse, UploadMedia422JSONResponse, UploadMediaRequestObject, UploadMediaResponseObject, bytesReaderOf(), sniffContentType() (+8 more)

### Community 60 - "internal/connector/smpp (+4 files)"
Cohesion: 0.11
Nodes (21): SMPPBind, SMPPConfig, SMPPEvents, lateEvents(), TestADeadHostDoesNotHoldTheConsole(), TestADispatchAfterTheWindowClosesIsRefused(), TestALateSubmitResponseIsStillRecorded(), TestAReceiptNamesTheCarrierItArrivedOn() (+13 more)

### Community 61 - "db/migrations/00090_access_log_and_impersonation (+4 files)"
Cohesion: 0.10
Nodes (24): operator_audit_log, operator_audit_log_append_only, operator_audit_log_recent, operator_sessions, operator_sessions_operator, operator_users, rate_overrides, routes (+16 more)

### Community 62 - "internal/api/postpaid_test (+1 files)"
Cohesion: 0.16
Nodes (29): accountInvoiceBody, tenantPaymentBody, creditPath(), issueCreditResult, inrBalance(), TestACreditOutsideTheRulesIsRefusedAndMovesNothing(), TestAnOperatorCreditsATenantAndTheTenantSeesTheMoney(), TestAnOperatorReadsATenantsBalances() (+21 more)

### Community 63 - "internal/gen/api/control.gen (+2 files) #2"
Cohesion: 0.09
Nodes (18): Conversation, ConversationChannelId, ConversationDetail, conversationDetailJSON, conversationJSON, ConversationMessage, ConversationMessage_Status, ConversationMessageDirection (+10 more)

### Community 64 - "internal/gen/api/control.gen (+4 files) #2"
Cohesion: 0.10
Nodes (9): EnrollMfa200JSONResponse, EnrollMfaRequestObject, EnrollMfaResponseObject, OperatorEnrollMfa200JSONResponse, OperatorEnrollMfa401JSONResponse, OperatorEnrollMfaRequestObject, OperatorEnrollMfaResponseObject, isDark() (+1 more)

### Community 65 - "internal/domain/messaging/gate_test (+6 files)"
Cohesion: 0.10
Nodes (28): enumRoute, MessageRefusalCode, Check(), GateFailureCode(), TestAMessageWithAnUnfilledVariableIsRefused(), TestAnUnfilledVariableIsReportedBeforeTheCarriersVerdict(), TestATemplatelessSendIsAllowed(), TestComplianceFailuresAreReportedBeforeMoney() (+20 more)

### Community 66 - "internal/gen/api/control.gen (+1 files) #5"
Cohesion: 0.08
Nodes (12): GetMe200JSONResponse, GetMe401JSONResponse, impersonatedBy, meReply, UpdateMe200JSONResponse, UpdateMe401JSONResponse, UpdateMe403JSONResponse, UpdateMe422JSONResponse (+4 more)

### Community 67 - "internal/store/journeys (+5 files)"
Cohesion: 0.12
Nodes (18): Journey, JourneyDetail, JourneyStatus, journeySteps(), userOrNil(), ActiveJourneys(), CountJourneyFunnel(), CreateJourney() (+10 more)

### Community 68 - "internal/gen/api/control.gen (+2 files) #3"
Cohesion: 0.11
Nodes (14): ListVerificationAttempts200JSONResponse, ListVerificationAttempts404JSONResponse, ListVerificationAttempts422JSONResponse, ListVerificationAttemptsParams, ListVerificationAttemptsRequestObject, ListVerificationAttemptsResponseObject, Verification, VerificationAttempt (+6 more)

### Community 69 - "db/migrations/00003_identity (+5 files)"
Cohesion: 0.10
Nodes (17): email_verifications, password_resets, sessions, sessions_tenant_user, tenant_users, users, create_session(), create_tenant_membership() (+9 more)

### Community 70 - ".github/workflows/claude"
Cohesion: 0.07
Nodes (28): if, permissions, runs-on, steps, types, types, jobs, claude (+20 more)

### Community 71 - "internal/gen/api/control.gen (+2 files) #4"
Cohesion: 0.09
Nodes (23): AddIpAllowlistEntryJSONBody, ApiKey, ApiKeyCreated, ApiKeyPage, ApiKeyScope, ApiScope, CreateApiKeyJSONBody, CreateWebhookEndpointJSONBody (+15 more)

### Community 72 - "internal/gen/api/control.gen (+1 files) #6"
Cohesion: 0.10
Nodes (8): Campaign_Link, CreateCampaignJSONBody_Link, EstimateCampaignJSONBody_Link, ShortLinkSpec, TestSendRequest, TestSendRequest_Link, campaignLinkOut(), estimateLink()

### Community 73 - "internal/gen/api/control.gen #7"
Cohesion: 0.10
Nodes (8): Login200JSONResponse, Login401JSONResponse, Login422JSONResponse, LoginMfaChallengeResult, LoginMfaChallengeResultKind, LoginResult, LoginSessionResult, LoginSessionResultKind

### Community 74 - "internal/gen/api/control.gen #8"
Cohesion: 0.10
Nodes (8): OperatorLogin200JSONResponse, OperatorLogin401JSONResponse, OperatorLogin422JSONResponse, OperatorLoginMfaChallengeResult, OperatorLoginMfaChallengeResultKind, OperatorLoginResult, OperatorLoginSessionResult, OperatorLoginSessionResultKind

### Community 75 - "internal/gen/api/control.gen (+4 files) #3"
Cohesion: 0.10
Nodes (22): AlertRules, AlertRulesPatch, AnalyticsRange, CreateScheduledReportJSONBody, DeliveryFloorRule, LowBalanceRule, OperatorMarginGroup, OperatorMarginReport (+14 more)

### Community 76 - "internal/gen/api/control.gen (+1 files) #7"
Cohesion: 0.12
Nodes (9): GetAnalyticsParams, GetAnalyticsRequestObject, GetAnalyticsResponseObject, UpdateDefaultRate200JSONResponse, UpdateDefaultRate403JSONResponse, UpdateDefaultRate404JSONResponse, UpdateDefaultRateJSONRequestBody, UpdateDefaultRateRequestObject (+1 more)

### Community 77 - ".github/workflows/claude-code-review"
Cohesion: 0.08
Nodes (24): permissions, runs-on, steps, jobs, claude-review, name, on, pull_request (+16 more)

### Community 78 - "internal/gen/api/control.gen (+1 files) #8"
Cohesion: 0.14
Nodes (11): ChiServerOptions, GetRateCardRequestObject, GetRateCardResponseObject, GetVerifyServiceRequestObject, GetVerifyServiceResponseObject, MiddlewareFunc, ServerInterface, Handler() (+3 more)

### Community 79 - "internal/api/whatsapp (+6 files)"
Cohesion: 0.13
Nodes (6): whatsAppWebhook, dictionaryRow(), readRuleBody(), senderResponse(), ForgetFailureRules(), SenderKey()

### Community 80 - "internal/gen/api/control.gen (+1 files) #9"
Cohesion: 0.15
Nodes (10): DeleteWebhookEndpointRequestObject, DeleteWebhookEndpointResponseObject, GetInvoiceRequestObject, GetInvoiceResponseObject, strictHandler, StrictHTTPServerOptions, StrictMiddlewareFunc, StrictServerInterface (+2 more)

### Community 81 - "internal/gen/api/control.gen #9"
Cohesion: 0.13
Nodes (7): WaButton, WaCtaCallButton, WaCtaCallButtonType, WaCtaUrlButton, WaCtaUrlButtonType, WaQuickReplyButton, WaQuickReplyButtonType

### Community 82 - "internal/gen/api/control.gen (+4 files) #4"
Cohesion: 0.16
Nodes (16): NewSupportTicketRequest, SupportMessage, SupportMessageAuthor, SupportTicket, SupportTicketDetail, SupportTicketPage, TicketCategory, TicketStatus (+8 more)

### Community 83 - "internal/store/wallet (+3 files)"
Cohesion: 0.15
Nodes (19): AppendLedgerEntries(), AppendLedgerEntry(), appendLedgerInTx(), applyAutoRecharge(), IsCredit(), LedgerPage(), ListWalletBalances(), nullableID() (+11 more)

### Community 84 - "internal/gen/api/control.gen (+1 files) #10"
Cohesion: 0.11
Nodes (9): VoidTenantPayment200JSONResponse, VoidTenantPayment401JSONResponse, VoidTenantPayment403JSONResponse, VoidTenantPayment404JSONResponse, VoidTenantPayment409JSONResponse, VoidTenantPayment422JSONResponse, VoidTenantPaymentJSONRequestBody, VoidTenantPaymentRequestObject (+1 more)

### Community 85 - "internal/sending/dnd (+3 files)"
Cohesion: 0.15
Nodes (14): dndRegister(), FakeLineLookup, LineInfo, LineLookup, IsE164(), CacheDNDLookups(), TestAResultIsCachedForADay(), cachedAnswer (+6 more)

### Community 86 - "cmd/gen-unimplemented/main (+1 files)"
Cohesion: 0.13
Nodes (11): fatal(), findInterface(), isBuiltin(), main(), qualify(), qualifyType(), assignedLiterals(), calleeName() (+3 more)

### Community 87 - "internal/connector/rcs_airtel (+4 files)"
Cohesion: 0.17
Nodes (8): airtelEnvelope, AirtelRCS, isAirtelUnreachable(), checkEach(), dedupe(), TestAnUnconfiguredCarrierSaysSoRatherThanReportingEveryoneUnreachable(), TestAnUnrecognisedCarrierStateIsPendingNotApproved(), normaliseCarrierTemplateStatus()

### Community 88 - ".github/workflows/deploy"
Cohesion: 0.09
Nodes (21): concurrency, cancel-in-progress, group, name, runs-on, steps, env, GOOSE_VERSION (+13 more)

### Community 89 - "internal/connector/rcs_vi (+3 files)"
Cohesion: 0.14
Nodes (7): acceptAll, mailRecorder, sentMail, ViRCS, JioErrorCode(), jioResponseCode(), viSendErrorCode()

### Community 90 - "internal/gen/api/control.gen (+2 files) #5"
Cohesion: 0.13
Nodes (8): CheckVerification200JSONResponse, CheckVerification403JSONResponse, CheckVerification404JSONResponse, CheckVerification409JSONResponse, CheckVerification422JSONResponse, CheckVerificationJSONRequestBody, CheckVerificationRequestObject, CheckVerificationResponseObject

### Community 91 - "internal/connector/rcs_jio_test (+3 files)"
Cohesion: 0.11
Nodes (17): countingSandbox, metaSlot, fakeJio, airtelStub(), TestAirtelBulkCheckUsesTheBulkEndpointAtOrAboveItsFloor(), TestAirtelReturnsTheFeaturesAHandsetSupports(), TestAirtelSmallListFallsBackToSingleChecksInInputOrder(), TestAirtelUnreachableHandsetIsAnAnswerNotAnError() (+9 more)

### Community 92 - "internal/gen/api/control.gen (+2 files) #6"
Cohesion: 0.12
Nodes (9): CreateTemplate201JSONResponse, CreateTemplate409JSONResponse, CreateTemplate422JSONResponse, CreateTemplate429JSONResponse, CreateTemplateJSONRequestBody, CreateTemplateRequestObject, CreateTemplateResponseObject, tooManyTemplates (+1 more)

### Community 93 - "internal/api/limit_bounds_test (+7 files)"
Cohesion: 0.11
Nodes (18): limitBounds, newContractValidator(), statusKey(), TestImplementedOperationsMatchTheContract(), TestEverySubscribableEventIsTheContractsList(), TestEveryRefusalCodeHasADictionaryRow(), declaredLimit(), requiredQuery() (+10 more)

### Community 94 - "internal/api/team_test (+3 files)"
Cohesion: 0.16
Nodes (18): TeamMember, TeamMemberPage, TeamMemberStatus, TeamRole, TestGetMeReturnsEveryContractField(), teamMemberResponse(), listTeam(), TestAnAdminCannotPromoteAnExistingMemberToOwner() (+10 more)

### Community 95 - "internal/connector/rcs_trustsignal (+2 files)"
Cohesion: 0.13
Nodes (9): RCSSuggestion, TrustsignalRCS, trustsignalReply, trustsignalTemplate, RenderTrustsignalText(), TestTrustsignalHasNoCapabilityLookup(), trustsignalErrorCode(), trustsignalSuggestions() (+1 more)

### Community 96 - "deploy/docker-compose.local"
Cohesion: 0.10
Nodes (20): build, container_name, env_file, environment, image, ports, container_name, PPROF_ADDR (+12 more)

### Community 97 - "internal/domain/rcs/content (+1 files)"
Cohesion: 0.24
Nodes (19): asObject(), list(), optionalText(), RichFeatures(), card(), carousel(), check(), reply() (+11 more)

### Community 98 - "internal/gen/api/control.gen (+1 files) #11"
Cohesion: 0.14
Nodes (15): CreateFailureReasonRequest, ErrorBreakdown, FailureFixAction, FailureFixActionKind, FailureLayer, FailureReasonMatch, FailureReasonMatchKind, FailureReasonPage (+7 more)

### Community 99 - "internal/gen/api/control.gen (+1 files) #12"
Cohesion: 0.13
Nodes (8): CompleteWaEmbeddedSignup200JSONResponse, CompleteWaEmbeddedSignup401JSONResponse, CompleteWaEmbeddedSignup409JSONResponse, CompleteWaEmbeddedSignup422JSONResponse, CompleteWaEmbeddedSignup429JSONResponse, CompleteWaEmbeddedSignupJSONRequestBody, CompleteWaEmbeddedSignupRequestObject, CompleteWaEmbeddedSignupResponseObject

### Community 100 - "internal/gen/api/control.gen (+1 files) #13"
Cohesion: 0.13
Nodes (8): EditRateOverride200JSONResponse, EditRateOverride401JSONResponse, EditRateOverride403JSONResponse, EditRateOverride404JSONResponse, EditRateOverride422JSONResponse, EditRateOverrideJSONRequestBody, EditRateOverrideRequestObject, EditRateOverrideResponseObject

### Community 101 - "internal/gen/api/control.gen (+1 files) #14"
Cohesion: 0.10
Nodes (8): GetOperatorTenantEmail200JSONResponse, GetOperatorTenantEmail401JSONResponse, GetOperatorTenantEmail404JSONResponse, operatorEmailResponse, PauseTenantEmail200JSONResponse, PauseTenantEmail401JSONResponse, PauseTenantEmail404JSONResponse, PauseTenantEmail409JSONResponse

### Community 102 - "internal/gen/api/control.gen (+1 files) #15"
Cohesion: 0.13
Nodes (8): ThrottleTenant200JSONResponse, ThrottleTenant401JSONResponse, ThrottleTenant403JSONResponse, ThrottleTenant404JSONResponse, ThrottleTenant422JSONResponse, ThrottleTenantJSONRequestBody, ThrottleTenantRequestObject, ThrottleTenantResponseObject

### Community 103 - "internal/gen/api/control.gen (+1 files) #16"
Cohesion: 0.13
Nodes (8): UpdateChatbot200JSONResponse, UpdateChatbot403JSONResponse, UpdateChatbot404JSONResponse, UpdateChatbot409JSONResponse, UpdateChatbot422JSONResponse, UpdateChatbotJSONRequestBody, UpdateChatbotRequestObject, UpdateChatbotResponseObject

### Community 104 - "internal/gen/api/control.gen (+1 files) #17"
Cohesion: 0.13
Nodes (8): UpdateConnection200JSONResponse, UpdateConnection401JSONResponse, UpdateConnection404JSONResponse, UpdateConnection409JSONResponse, UpdateConnection422JSONResponse, UpdateConnectionJSONRequestBody, UpdateConnectionRequestObject, UpdateConnectionResponseObject

### Community 105 - "internal/gen/api/control.gen (+1 files) #18"
Cohesion: 0.13
Nodes (8): UpdateContact200JSONResponse, UpdateContact401JSONResponse, UpdateContact404JSONResponse, UpdateContact409JSONResponse, UpdateContact422JSONResponse, UpdateContactJSONRequestBody, UpdateContactRequestObject, UpdateContactResponseObject

### Community 106 - "internal/gen/api/control.gen (+1 files) #19"
Cohesion: 0.13
Nodes (8): UpdateSenderId200JSONResponse, UpdateSenderId401JSONResponse, UpdateSenderId404JSONResponse, UpdateSenderId409JSONResponse, UpdateSenderId422JSONResponse, UpdateSenderIdJSONRequestBody, UpdateSenderIdRequestObject, UpdateSenderIdResponseObject

### Community 107 - "internal/gen/api/control.gen (+1 files) #20"
Cohesion: 0.13
Nodes (8): UpdateTeamMemberRole200JSONResponse, UpdateTeamMemberRole401JSONResponse, UpdateTeamMemberRole403JSONResponse, UpdateTeamMemberRole404JSONResponse, UpdateTeamMemberRole422JSONResponse, UpdateTeamMemberRoleJSONRequestBody, UpdateTeamMemberRoleRequestObject, UpdateTeamMemberRoleResponseObject

### Community 108 - "internal/gen/api/control.gen (+1 files) #21"
Cohesion: 0.13
Nodes (8): UpdateTemplate200JSONResponse, UpdateTemplate401JSONResponse, UpdateTemplate404JSONResponse, UpdateTemplate409JSONResponse, UpdateTemplate422JSONResponse, UpdateTemplateJSONRequestBody, UpdateTemplateRequestObject, UpdateTemplateResponseObject

### Community 109 - "internal/api/rcs_carrier_test (+5 files)"
Cohesion: 0.18
Nodes (6): stubRegistrar, RCSCard, RCSTemplateRegistrar, RCSTemplateRegistration, RCSTemplateSpec, TestViHasNoTemplateAPIAndSaysSo()

### Community 110 - ".github/workflows/handoff-sender"
Cohesion: 0.10
Nodes (19): env, GH_TOKEN, HANDOFF_GLOB, TARGET_REPO, jobs, send, name, on (+11 more)

### Community 111 - "internal/store/server_log (+4 files)"
Cohesion: 0.18
Nodes (7): sharedClickHouse(), TestADroppedHandleRedialsImmediately(), TestAFailedDialStillBacksOff(), TestServerLogNeverBlocksTheCaller(), ClickHousePool, ServerLog, serverLogRow

### Community 112 - "internal/gen/api/control.gen #10"
Cohesion: 0.14
Nodes (4): Campaign_Fallback, CampaignFallback, CreateCampaignJSONBody_Fallback, EstimateCampaignJSONBody_Fallback

### Community 113 - "internal/gen/api/control.gen (+2 files) #7"
Cohesion: 0.16
Nodes (7): CancelCampaign200JSONResponse, CancelCampaign401JSONResponse, CancelCampaign404JSONResponse, CancelCampaign409JSONResponse, CancelCampaignRequestObject, CancelCampaignResponseObject, haltConflict()

### Community 114 - "internal/gen/api/control.gen (+1 files) #22"
Cohesion: 0.15
Nodes (8): CreateCampaign201JSONResponse, CreateCampaign401JSONResponse, CreateCampaign402JSONResponse, CreateCampaign422JSONResponse, CreateCampaignJSONRequestBody, CreateCampaignParams, CreateCampaignRequestObject, CreateCampaignResponseObject

### Community 115 - "internal/gen/api/control.gen #11"
Cohesion: 0.11
Nodes (12): CreateTemplateJSONBody, WaMetaCategory, WaRejectionReason, WaTemplateButton, WaTemplateButtonType, WaTemplateComponent, WaTemplateComponentFormat, WaTemplateComponentType (+4 more)

### Community 116 - "internal/api/events_campaign_internal_test (+2 files)"
Cohesion: 0.18
Nodes (14): frame, haltOutcome, TenantEvent, haltVerb(), drain(), listen(), redisForTest(), TestASingleCampaignProgressChangePublishesOnce() (+6 more)

### Community 117 - "internal/gen/api/control.gen (+2 files) #8"
Cohesion: 0.16
Nodes (7): RejectSenderItem200JSONResponse, RejectSenderItem401JSONResponse, RejectSenderItem404JSONResponse, RejectSenderItem422JSONResponse, RejectSenderItemJSONRequestBody, RejectSenderItemRequestObject, RejectSenderItemResponseObject

### Community 118 - "internal/gen/api/control.gen (+2 files) #9"
Cohesion: 0.16
Nodes (7): RejectTemplateItem200JSONResponse, RejectTemplateItem401JSONResponse, RejectTemplateItem404JSONResponse, RejectTemplateItem422JSONResponse, RejectTemplateItemJSONRequestBody, RejectTemplateItemRequestObject, RejectTemplateItemResponseObject

### Community 119 - "internal/gen/api/control.gen (+2 files) #10"
Cohesion: 0.18
Nodes (8): Signup200JSONResponse, Signup403JSONResponse, Signup409JSONResponse, Signup422JSONResponse, SignupJSONRequestBody, SignupParams, SignupRequestObject, SignupResponseObject

### Community 120 - "internal/gen/api/control.gen (+1 files) #23"
Cohesion: 0.14
Nodes (7): AddOperatorSupportMessage200JSONResponse, AddOperatorSupportMessage401JSONResponse, AddOperatorSupportMessage404JSONResponse, AddOperatorSupportMessage422JSONResponse, AddOperatorSupportMessageJSONRequestBody, AddOperatorSupportMessageRequestObject, AddOperatorSupportMessageResponseObject

### Community 121 - "internal/gen/api/control.gen (+1 files) #24"
Cohesion: 0.14
Nodes (7): AddPaymentMethod201JSONResponse, AddPaymentMethod401JSONResponse, AddPaymentMethod403JSONResponse, AddPaymentMethod422JSONResponse, AddPaymentMethodJSONRequestBody, AddPaymentMethodRequestObject, AddPaymentMethodResponseObject

### Community 122 - "internal/gen/api/control.gen (+1 files) #25"
Cohesion: 0.14
Nodes (7): AddSupportMessage200JSONResponse, AddSupportMessage401JSONResponse, AddSupportMessage404JSONResponse, AddSupportMessage422JSONResponse, AddSupportMessageJSONRequestBody, AddSupportMessageRequestObject, AddSupportMessageResponseObject

### Community 123 - "internal/gen/api/control.gen (+1 files) #26"
Cohesion: 0.16
Nodes (7): ApprovalQueueItemType, GetApprovalQueue200JSONResponse, GetApprovalQueue401JSONResponse, GetApprovalQueue422JSONResponse, GetApprovalQueueParams, GetApprovalQueueRequestObject, GetApprovalQueueResponseObject

### Community 124 - "internal/gen/api/control.gen (+2 files) #11"
Cohesion: 0.18
Nodes (5): ApproveSenderItemRequestObject, ApproveSenderItemResponseObject, GetAlertsRequestObject, GetAlertsResponseObject, Unimplemented

### Community 125 - "internal/gen/api/control.gen (+1 files) #27"
Cohesion: 0.14
Nodes (7): CreateChatbot201JSONResponse, CreateChatbot403JSONResponse, CreateChatbot409JSONResponse, CreateChatbot422JSONResponse, CreateChatbotJSONRequestBody, CreateChatbotRequestObject, CreateChatbotResponseObject

### Community 126 - "internal/gen/api/control.gen (+1 files) #28"
Cohesion: 0.14
Nodes (7): CreateConnection201JSONResponse, CreateConnection401JSONResponse, CreateConnection409JSONResponse, CreateConnection422JSONResponse, CreateConnectionJSONRequestBody, CreateConnectionRequestObject, CreateConnectionResponseObject

### Community 127 - "internal/gen/api/control.gen (+1 files) #29"
Cohesion: 0.14
Nodes (7): CreateLinkDomain201JSONResponse, CreateLinkDomain403JSONResponse, CreateLinkDomain409JSONResponse, CreateLinkDomain422JSONResponse, CreateLinkDomainJSONRequestBody, CreateLinkDomainRequestObject, CreateLinkDomainResponseObject

### Community 128 - "internal/gen/api/control.gen (+1 files) #30"
Cohesion: 0.14
Nodes (7): CreateVerifyService201JSONResponse, CreateVerifyService403JSONResponse, CreateVerifyService409JSONResponse, CreateVerifyService422JSONResponse, CreateVerifyServiceJSONRequestBody, CreateVerifyServiceRequestObject, CreateVerifyServiceResponseObject

### Community 129 - "internal/gen/api/control.gen (+2 files) #12"
Cohesion: 0.16
Nodes (6): DeleteRoute204Response, DeleteRoute401JSONResponse, DeleteRoute404JSONResponse, DeleteRoute422JSONResponse, DeleteRouteRequestObject, DeleteRouteResponseObject

### Community 130 - "internal/gen/api/control.gen (+1 files) #31"
Cohesion: 0.16
Nodes (7): GetErrorBreakdown200JSONResponse, GetErrorBreakdown422JSONResponse, GetErrorBreakdown503JSONResponse, GetErrorBreakdownParams, GetErrorBreakdownParamsRange, GetErrorBreakdownRequestObject, GetErrorBreakdownResponseObject

### Community 131 - "internal/gen/api/control.gen (+1 files) #32"
Cohesion: 0.16
Nodes (7): GetLatencyStats200JSONResponse, GetLatencyStats422JSONResponse, GetLatencyStats503JSONResponse, GetLatencyStatsParams, GetLatencyStatsParamsRange, GetLatencyStatsRequestObject, GetLatencyStatsResponseObject

### Community 132 - "internal/gen/api/control.gen (+3 files) #4"
Cohesion: 0.19
Nodes (5): GetOperatorSupportTicketRequestObject, GetOperatorSupportTicketResponseObject, RequestVoiceCallRequestObject, RequestVoiceCallResponseObject, errNotImplemented()

### Community 133 - "internal/gen/api/control.gen (+2 files) #13"
Cohesion: 0.16
Nodes (7): GetSso200JSONResponse, GetSso401JSONResponse, GetSsoRequestObject, GetSsoResponseObject, SsoConfig, SsoConfigProvider, toSSO()

### Community 134 - "internal/gen/api/control.gen (+1 files) #33"
Cohesion: 0.14
Nodes (7): InviteTeamMember201JSONResponse, InviteTeamMember401JSONResponse, InviteTeamMember403JSONResponse, InviteTeamMember422JSONResponse, InviteTeamMemberJSONRequestBody, InviteTeamMemberRequestObject, InviteTeamMemberResponseObject

### Community 135 - "internal/gen/api/control.gen (+1 files) #34"
Cohesion: 0.16
Nodes (7): ListAccountInvoices200JSONResponse, ListAccountInvoices401JSONResponse, ListAccountInvoices422JSONResponse, ListAccountInvoicesParams, ListAccountInvoicesParamsStatus, ListAccountInvoicesRequestObject, ListAccountInvoicesResponseObject

### Community 136 - "internal/gen/api/control.gen (+1 files) #35"
Cohesion: 0.16
Nodes (7): ListInvoices200JSONResponse, ListInvoices401JSONResponse, ListInvoices403JSONResponse, ListInvoices422JSONResponse, ListInvoicesParams, ListInvoicesRequestObject, ListInvoicesResponseObject

### Community 137 - "internal/gen/api/control.gen (+1 files) #36"
Cohesion: 0.16
Nodes (7): ListOperatorTenantSenders200JSONResponse, ListOperatorTenantSenders401JSONResponse, ListOperatorTenantSenders404JSONResponse, ListOperatorTenantSenders422JSONResponse, ListOperatorTenantSendersParams, ListOperatorTenantSendersRequestObject, ListOperatorTenantSendersResponseObject

### Community 138 - "internal/gen/api/control.gen (+1 files) #37"
Cohesion: 0.16
Nodes (7): ListTenantPayments200JSONResponse, ListTenantPayments401JSONResponse, ListTenantPayments404JSONResponse, ListTenantPayments422JSONResponse, ListTenantPaymentsParams, ListTenantPaymentsRequestObject, ListTenantPaymentsResponseObject

### Community 139 - "internal/gen/api/control.gen (+1 files) #38"
Cohesion: 0.16
Nodes (7): ListWebhookEvents200JSONResponse, ListWebhookEvents403JSONResponse, ListWebhookEvents404JSONResponse, ListWebhookEvents422JSONResponse, ListWebhookEventsParams, ListWebhookEventsRequestObject, ListWebhookEventsResponseObject

### Community 140 - "internal/gen/api/control.gen (+1 files) #39"
Cohesion: 0.14
Nodes (7): LookupNumber200JSONResponse, LookupNumber403JSONResponse, LookupNumber409JSONResponse, LookupNumber422JSONResponse, LookupNumberJSONRequestBody, LookupNumberRequestObject, LookupNumberResponseObject

### Community 141 - "internal/gen/api/control.gen #12"
Cohesion: 0.12
Nodes (12): OperatorMessageDetail, OperatorMessageDetailSource, OperatorMessageDetailStatus, OperatorMessagePage, OperatorMessageSentBy, OperatorMessageSentByKind, OperatorMessageSentByVia, OperatorMessageSource (+4 more)

### Community 142 - "internal/gen/api/control.gen (+1 files) #40"
Cohesion: 0.14
Nodes (7): PutBranding200JSONResponse, PutBranding403JSONResponse, PutBranding409JSONResponse, PutBranding422JSONResponse, PutBrandingJSONRequestBody, PutBrandingRequestObject, PutBrandingResponseObject

### Community 143 - "internal/gen/api/control.gen (+1 files) #41"
Cohesion: 0.16
Nodes (7): PutFrequencyCap200JSONResponse, PutFrequencyCap403JSONResponse, PutFrequencyCap422JSONResponse, PutFrequencyCapJSONRequestBody, PutFrequencyCapParamsChannel, PutFrequencyCapRequestObject, PutFrequencyCapResponseObject

### Community 144 - "internal/gen/api/control.gen (+1 files) #42"
Cohesion: 0.14
Nodes (7): PutWebhookIntegration200JSONResponse, PutWebhookIntegration403JSONResponse, PutWebhookIntegration404JSONResponse, PutWebhookIntegration422JSONResponse, PutWebhookIntegrationJSONRequestBody, PutWebhookIntegrationRequestObject, PutWebhookIntegrationResponseObject

### Community 145 - "internal/gen/api/control.gen (+1 files) #43"
Cohesion: 0.14
Nodes (7): RecordContactConsent200JSONResponse, RecordContactConsent401JSONResponse, RecordContactConsent404JSONResponse, RecordContactConsent422JSONResponse, RecordContactConsentJSONRequestBody, RecordContactConsentRequestObject, RecordContactConsentResponseObject

### Community 146 - "internal/gen/api/control.gen (+1 files) #44"
Cohesion: 0.14
Nodes (7): RejectRegistrationItem200JSONResponse, RejectRegistrationItem401JSONResponse, RejectRegistrationItem404JSONResponse, RejectRegistrationItem422JSONResponse, RejectRegistrationItemJSONRequestBody, RejectRegistrationItemRequestObject, RejectRegistrationItemResponseObject

### Community 147 - "internal/gen/api/control.gen (+1 files) #45"
Cohesion: 0.14
Nodes (7): ReplyToConversation200JSONResponse, ReplyToConversation401JSONResponse, ReplyToConversation404JSONResponse, ReplyToConversation422JSONResponse, ReplyToConversationJSONRequestBody, ReplyToConversationRequestObject, ReplyToConversationResponseObject

### Community 148 - "internal/gen/api/control.gen (+2 files) #14"
Cohesion: 0.17
Nodes (6): ResumeTenantEmail200JSONResponse, ResumeTenantEmail401JSONResponse, ResumeTenantEmail404JSONResponse, ResumeTenantEmail409JSONResponse, ResumeTenantEmailRequestObject, ResumeTenantEmailResponseObject

### Community 149 - "internal/api/operator (+2 files) #1"
Cohesion: 0.24
Nodes (11): auditDetail(), creditLimitCurrency(), creditLimitMinor(), tenantActionError(), tenantStanding(), toTenantDetail(), TenantStatusKey(), SetTenantFlag() (+3 more)

### Community 150 - "internal/gen/api/control.gen (+1 files) #46"
Cohesion: 0.14
Nodes (7): SubmitRcsAgentVerification200JSONResponse, SubmitRcsAgentVerification404JSONResponse, SubmitRcsAgentVerification409JSONResponse, SubmitRcsAgentVerification422JSONResponse, SubmitRcsAgentVerificationJSONRequestBody, SubmitRcsAgentVerificationRequestObject, SubmitRcsAgentVerificationResponseObject

### Community 151 - "internal/gen/api/control.gen (+1 files) #47"
Cohesion: 0.14
Nodes (7): TopUpWallet201JSONResponse, TopUpWallet401JSONResponse, TopUpWallet403JSONResponse, TopUpWallet422JSONResponse, TopUpWalletJSONRequestBody, TopUpWalletRequestObject, TopUpWalletResponseObject

### Community 152 - "internal/gen/api/control.gen (+1 files) #48"
Cohesion: 0.14
Nodes (7): UpdateAlerts200JSONResponse, UpdateAlerts401JSONResponse, UpdateAlerts403JSONResponse, UpdateAlerts422JSONResponse, UpdateAlertsJSONRequestBody, UpdateAlertsRequestObject, UpdateAlertsResponseObject

### Community 153 - "internal/gen/api/control.gen (+1 files) #49"
Cohesion: 0.14
Nodes (7): UpdateAutoRecharge200JSONResponse, UpdateAutoRecharge401JSONResponse, UpdateAutoRecharge403JSONResponse, UpdateAutoRecharge422JSONResponse, UpdateAutoRechargeJSONRequestBody, UpdateAutoRechargeRequestObject, UpdateAutoRechargeResponseObject

### Community 154 - "internal/gen/api/control.gen (+1 files) #50"
Cohesion: 0.14
Nodes (7): UpdateContactList200JSONResponse, UpdateContactList401JSONResponse, UpdateContactList404JSONResponse, UpdateContactList422JSONResponse, UpdateContactListJSONRequestBody, UpdateContactListRequestObject, UpdateContactListResponseObject

### Community 155 - "internal/gen/api/control.gen (+1 files) #51"
Cohesion: 0.14
Nodes (7): UpdateDataRetention200JSONResponse, UpdateDataRetention401JSONResponse, UpdateDataRetention403JSONResponse, UpdateDataRetention422JSONResponse, UpdateDataRetentionJSONRequestBody, UpdateDataRetentionRequestObject, UpdateDataRetentionResponseObject

### Community 156 - "internal/gen/api/control.gen (+1 files) #52"
Cohesion: 0.14
Nodes (7): UpdateFailureReason200JSONResponse, UpdateFailureReason401JSONResponse, UpdateFailureReason404JSONResponse, UpdateFailureReason422JSONResponse, UpdateFailureReasonJSONRequestBody, UpdateFailureReasonRequestObject, UpdateFailureReasonResponseObject

### Community 157 - "internal/gen/api/control.gen (+1 files) #53"
Cohesion: 0.14
Nodes (7): UpdateJourney200JSONResponse, UpdateJourney401JSONResponse, UpdateJourney404JSONResponse, UpdateJourney422JSONResponse, UpdateJourneyJSONRequestBody, UpdateJourneyRequestObject, UpdateJourneyResponseObject

### Community 158 - "internal/gen/api/control.gen (+1 files) #54"
Cohesion: 0.14
Nodes (7): UpdateRcsAgent200JSONResponse, UpdateRcsAgent404JSONResponse, UpdateRcsAgent409JSONResponse, UpdateRcsAgent422JSONResponse, UpdateRcsAgentJSONRequestBody, UpdateRcsAgentRequestObject, UpdateRcsAgentResponseObject

### Community 159 - "internal/gen/api/control.gen (+1 files) #55"
Cohesion: 0.14
Nodes (7): UpdateRoute200JSONResponse, UpdateRoute401JSONResponse, UpdateRoute404JSONResponse, UpdateRoute422JSONResponse, UpdateRouteJSONRequestBody, UpdateRouteRequestObject, UpdateRouteResponseObject

### Community 160 - "internal/gen/api/control.gen (+1 files) #56"
Cohesion: 0.14
Nodes (7): UpdateSso200JSONResponse, UpdateSso401JSONResponse, UpdateSso403JSONResponse, UpdateSso422JSONResponse, UpdateSsoJSONRequestBody, UpdateSsoRequestObject, UpdateSsoResponseObject

### Community 161 - "internal/gen/api/control.gen (+1 files) #57"
Cohesion: 0.14
Nodes (7): UpdateWebhookEndpoint200JSONResponse, UpdateWebhookEndpoint403JSONResponse, UpdateWebhookEndpoint404JSONResponse, UpdateWebhookEndpoint422JSONResponse, UpdateWebhookEndpointJSONRequestBody, UpdateWebhookEndpointRequestObject, UpdateWebhookEndpointResponseObject

### Community 162 - "cmd/operator-admin/main (+3 files)"
Cohesion: 0.13
Nodes (17): confirm(), create(), launchRCSAgent(), main(), readPassword(), roleFlag(), run(), sendShare() (+9 more)

### Community 163 - "internal/api/abuse_guard_test (+2 files)"
Cohesion: 0.19
Nodes (18): clearAbuseState(), guardHarness(), retryAfter(), TestABanBehindTheDashboardFallsOnTheUser(), TestAnAddressBannedAgainIsBannedLonger(), TestAnAddressOverItsLimitIsBannedAndOthersAreNot(), TestAnAPIKeyIsNotBannedForVolumeButMadeUpKeysAre(), TestAnIgnoredNetworkIsNeverLimited() (+10 more)

### Community 164 - "internal/gen/api/control.gen (+1 files) #58"
Cohesion: 0.15
Nodes (6): DeleteLinkDomain204Response, DeleteLinkDomain403JSONResponse, DeleteLinkDomain404JSONResponse, DeleteLinkDomain409JSONResponse, DeleteLinkDomainRequestObject, DeleteLinkDomainResponseObject

### Community 165 - "internal/gen/api/control.gen (+1 files) #59"
Cohesion: 0.15
Nodes (6): DeleteTemplate204Response, DeleteTemplate401JSONResponse, DeleteTemplate404JSONResponse, DeleteTemplate409JSONResponse, DeleteTemplateRequestObject, DeleteTemplateResponseObject

### Community 166 - "internal/gen/api/control.gen (+2 files) #15"
Cohesion: 0.18
Nodes (6): EstimateCost200JSONResponse, EstimateCost401JSONResponse, EstimateCost422JSONResponse, EstimateCostJSONRequestBody, EstimateCostRequestObject, EstimateCostResponseObject

### Community 167 - "internal/gen/api/control.gen (+1 files) #60"
Cohesion: 0.15
Nodes (6): GetMessage200JSONResponse, GetMessage401JSONResponse, GetMessage403JSONResponse, GetMessage404JSONResponse, GetMessageRequestObject, GetMessageResponseObject

### Community 168 - "internal/gen/api/control.gen (+1 files) #61"
Cohesion: 0.18
Nodes (7): ImportContacts200JSONResponse, ImportContacts401JSONResponse, ImportContacts422JSONResponse, ImportContactsJSONRequestBody, ImportContactsParams, ImportContactsRequestObject, ImportContactsResponseObject

### Community 169 - "internal/gen/api/control.gen (+1 files) #62"
Cohesion: 0.15
Nodes (6): PauseCampaign200JSONResponse, PauseCampaign401JSONResponse, PauseCampaign404JSONResponse, PauseCampaign409JSONResponse, PauseCampaignRequestObject, PauseCampaignResponseObject

### Community 170 - "internal/gen/api/control.gen (+1 files) #63"
Cohesion: 0.15
Nodes (6): RunChannelGoLiveCheck200JSONResponse, RunChannelGoLiveCheck401JSONResponse, RunChannelGoLiveCheck404JSONResponse, RunChannelGoLiveCheck409JSONResponse, RunChannelGoLiveCheckRequestObject, RunChannelGoLiveCheckResponseObject

### Community 171 - "internal/gen/api/control.gen (+1 files) #64"
Cohesion: 0.15
Nodes (6): VerifyEmailDns200JSONResponse, VerifyEmailDns401JSONResponse, VerifyEmailDns404JSONResponse, VerifyEmailDns409JSONResponse, VerifyEmailDnsRequestObject, VerifyEmailDnsResponseObject

### Community 172 - "internal/gen/api/control.gen (+2 files) #16"
Cohesion: 0.20
Nodes (5): ActivateJourney200JSONResponse, ActivateJourney404JSONResponse, ActivateJourney422JSONResponse, ActivateJourneyRequestObject, ActivateJourneyResponseObject

### Community 173 - "internal/gen/api/control.gen (+2 files) #17"
Cohesion: 0.20
Nodes (5): ApproveTemplateItem200JSONResponse, ApproveTemplateItem401JSONResponse, ApproveTemplateItem404JSONResponse, ApproveTemplateItemRequestObject, ApproveTemplateItemResponseObject

### Community 174 - "internal/gen/api/control.gen (+2 files) #18"
Cohesion: 0.20
Nodes (5): ArchiveJourney200JSONResponse, ArchiveJourney404JSONResponse, ArchiveJourney422JSONResponse, ArchiveJourneyRequestObject, ArchiveJourneyResponseObject

### Community 175 - "internal/gen/api/control.gen (+1 files) #65"
Cohesion: 0.14
Nodes (8): CheckRcsCapabilities200JSONResponse, CheckRcsCapabilities400JSONResponse, CheckRcsCapabilities401JSONResponse, CheckRcsCapabilities404JSONResponse, CheckRcsCapabilities422JSONResponse, CheckRcsCapabilities502JSONResponse, CheckRcsCapabilities503JSONResponse, rcsCarrierError()

### Community 176 - "internal/gen/api/control.gen (+1 files) #66"
Cohesion: 0.17
Nodes (6): ConfirmMfaEnrollment200JSONResponse, ConfirmMfaEnrollment401JSONResponse, ConfirmMfaEnrollment409JSONResponse, ConfirmMfaEnrollmentJSONRequestBody, ConfirmMfaEnrollmentRequestObject, ConfirmMfaEnrollmentResponseObject

### Community 177 - "internal/gen/api/control.gen (+1 files) #67"
Cohesion: 0.17
Nodes (6): ConfirmVoiceCode204Response, ConfirmVoiceCode404JSONResponse, ConfirmVoiceCode422JSONResponse, ConfirmVoiceCodeJSONRequestBody, ConfirmVoiceCodeRequestObject, ConfirmVoiceCodeResponseObject

### Community 178 - "internal/gen/api/control.gen (+1 files) #68"
Cohesion: 0.17
Nodes (6): CreateApiKey201JSONResponse, CreateApiKey403JSONResponse, CreateApiKey422JSONResponse, CreateApiKeyJSONRequestBody, CreateApiKeyRequestObject, CreateApiKeyResponseObject

### Community 179 - "internal/gen/api/control.gen (+1 files) #69"
Cohesion: 0.17
Nodes (6): CreateJourney201JSONResponse, CreateJourney401JSONResponse, CreateJourney422JSONResponse, CreateJourneyJSONRequestBody, CreateJourneyRequestObject, CreateJourneyResponseObject

### Community 180 - "internal/gen/api/control.gen (+1 files) #70"
Cohesion: 0.17
Nodes (6): CreateSenderId201JSONResponse, CreateSenderId409JSONResponse, CreateSenderId422JSONResponse, CreateSenderIdJSONRequestBody, CreateSenderIdRequestObject, CreateSenderIdResponseObject

### Community 181 - "internal/gen/api/control.gen (+1 files) #71"
Cohesion: 0.17
Nodes (6): CreateShortLink201JSONResponse, CreateShortLink403JSONResponse, CreateShortLink422JSONResponse, CreateShortLinkJSONRequestBody, CreateShortLinkRequestObject, CreateShortLinkResponseObject

### Community 182 - "internal/gen/api/control.gen (+1 files) #72"
Cohesion: 0.17
Nodes (6): CreateShortLinksBulk201JSONResponse, CreateShortLinksBulk403JSONResponse, CreateShortLinksBulk422JSONResponse, CreateShortLinksBulkJSONRequestBody, CreateShortLinksBulkRequestObject, CreateShortLinksBulkResponseObject

### Community 183 - "internal/gen/api/control.gen (+1 files) #73"
Cohesion: 0.17
Nodes (6): CreateWebhookEndpoint201JSONResponse, CreateWebhookEndpoint403JSONResponse, CreateWebhookEndpoint422JSONResponse, CreateWebhookEndpointJSONRequestBody, CreateWebhookEndpointRequestObject, CreateWebhookEndpointResponseObject

### Community 184 - "internal/gen/api/control.gen (+1 files) #74"
Cohesion: 0.17
Nodes (6): EstimateCampaign200JSONResponse, EstimateCampaign401JSONResponse, EstimateCampaign422JSONResponse, EstimateCampaignJSONRequestBody, EstimateCampaignRequestObject, EstimateCampaignResponseObject

### Community 185 - "internal/gen/api/control.gen (+1 files) #75"
Cohesion: 0.19
Nodes (6): GetAbuseQueue200JSONResponse, GetAbuseQueue401JSONResponse, GetAbuseQueue422JSONResponse, GetAbuseQueueParams, GetAbuseQueueRequestObject, GetAbuseQueueResponseObject

### Community 186 - "internal/gen/api/control.gen (+1 files) #76"
Cohesion: 0.19
Nodes (6): GetAuditLog200JSONResponse, GetAuditLog401JSONResponse, GetAuditLog422JSONResponse, GetAuditLogParams, GetAuditLogRequestObject, GetAuditLogResponseObject

### Community 187 - "internal/gen/api/control.gen (+1 files) #77"
Cohesion: 0.19
Nodes (6): GetFailureReasons200JSONResponse, GetFailureReasons401JSONResponse, GetFailureReasons422JSONResponse, GetFailureReasonsParams, GetFailureReasonsRequestObject, GetFailureReasonsResponseObject

### Community 188 - "internal/gen/api/control.gen (+1 files) #78"
Cohesion: 0.19
Nodes (6): GetOperatorSupportTickets200JSONResponse, GetOperatorSupportTickets401JSONResponse, GetOperatorSupportTickets422JSONResponse, GetOperatorSupportTicketsParams, GetOperatorSupportTicketsRequestObject, GetOperatorSupportTicketsResponseObject

### Community 189 - "internal/gen/api/control.gen (+1 files) #79"
Cohesion: 0.19
Nodes (6): GetSupportTickets200JSONResponse, GetSupportTickets401JSONResponse, GetSupportTickets422JSONResponse, GetSupportTicketsParams, GetSupportTicketsRequestObject, GetSupportTicketsResponseObject

### Community 190 - "internal/gen/api/control.gen (+1 files) #80"
Cohesion: 0.19
Nodes (6): GetUnmappedFailureCodes200JSONResponse, GetUnmappedFailureCodes401JSONResponse, GetUnmappedFailureCodes422JSONResponse, GetUnmappedFailureCodesParams, GetUnmappedFailureCodesRequestObject, GetUnmappedFailureCodesResponseObject

### Community 191 - "internal/gen/api/control.gen (+1 files) #81"
Cohesion: 0.19
Nodes (6): GetUserActivity200JSONResponse, GetUserActivity401JSONResponse, GetUserActivity422JSONResponse, GetUserActivityParams, GetUserActivityRequestObject, GetUserActivityResponseObject

### Community 192 - "internal/gen/api/control.gen (+1 files) #82"
Cohesion: 0.19
Nodes (6): ListApiKeys200JSONResponse, ListApiKeys403JSONResponse, ListApiKeys422JSONResponse, ListApiKeysParams, ListApiKeysRequestObject, ListApiKeysResponseObject

### Community 193 - "internal/gen/api/control.gen (+1 files) #83"
Cohesion: 0.19
Nodes (6): ListContactLists200JSONResponse, ListContactLists401JSONResponse, ListContactLists422JSONResponse, ListContactListsParams, ListContactListsRequestObject, ListContactListsResponseObject

### Community 194 - "internal/gen/api/control.gen (+1 files) #84"
Cohesion: 0.19
Nodes (6): ListContacts200JSONResponse, ListContacts401JSONResponse, ListContacts422JSONResponse, ListContactsParams, ListContactsRequestObject, ListContactsResponseObject

### Community 195 - "internal/gen/api/control.gen (+1 files) #85"
Cohesion: 0.19
Nodes (6): ListLedger200JSONResponse, ListLedger401JSONResponse, ListLedger422JSONResponse, ListLedgerParams, ListLedgerRequestObject, ListLedgerResponseObject

### Community 196 - "internal/gen/api/control.gen (+1 files) #86"
Cohesion: 0.19
Nodes (6): ListOperatorCampaigns200JSONResponse, ListOperatorCampaigns401JSONResponse, ListOperatorCampaigns422JSONResponse, ListOperatorCampaignsParams, ListOperatorCampaignsRequestObject, ListOperatorCampaignsResponseObject

### Community 197 - "internal/gen/api/control.gen (+2 files) #19"
Cohesion: 0.20
Nodes (5): PauseJourney200JSONResponse, PauseJourney404JSONResponse, PauseJourney422JSONResponse, PauseJourneyRequestObject, PauseJourneyResponseObject

### Community 198 - "internal/gen/api/control.gen (+2 files) #20"
Cohesion: 0.20
Nodes (5): ResumeJourney200JSONResponse, ResumeJourney404JSONResponse, ResumeJourney422JSONResponse, ResumeJourneyRequestObject, ResumeJourneyResponseObject

### Community 199 - "internal/gen/api/control.gen (+1 files) #87"
Cohesion: 0.17
Nodes (6): SendTestMessages202JSONResponse, SendTestMessages403JSONResponse, SendTestMessages422JSONResponse, SendTestMessagesJSONRequestBody, SendTestMessagesRequestObject, SendTestMessagesResponseObject

### Community 200 - "internal/api/operator (+2 files) #2"
Cohesion: 0.19
Nodes (9): routeActionDetail(), GetRoute(), MoveRoute(), SelectRoute(), SelectRouteForCarrier(), SetRouteStatus(), UpdateRouteCost(), TestRepricingARouteChangesTheCostAndNothingElse() (+1 more)

### Community 201 - "internal/gen/api/control.gen (+1 files) #88"
Cohesion: 0.19
Nodes (6): SuggestOperatorTenants200JSONResponse, SuggestOperatorTenants401JSONResponse, SuggestOperatorTenants422JSONResponse, SuggestOperatorTenantsParams, SuggestOperatorTenantsRequestObject, SuggestOperatorTenantsResponseObject

### Community 202 - "internal/gen/api/control.gen (+1 files) #89"
Cohesion: 0.17
Nodes (6): VerifyMfaChallenge200JSONResponse, VerifyMfaChallenge401JSONResponse, VerifyMfaChallenge410JSONResponse, VerifyMfaChallengeJSONRequestBody, VerifyMfaChallengeRequestObject, VerifyMfaChallengeResponseObject

### Community 203 - "internal/connector/smpp_inbound_test (+4 files)"
Cohesion: 0.14
Nodes (14): InboundSMS, TestAReceiptCarriesTheTimeTheHandsetGotIt(), TestAFailedReceiptKeepsItsReceiptErrorApartFromOurs(), TestAReceiptIDIsNeverReadFromTheEchoedText(), TestAReceiptKeepsTheCarriersOwnWords(), fieldStart(), deliverSM(), recordingBind() (+6 more)

### Community 204 - "db/migrations/00009_wallet (+2 files)"
Cohesion: 0.17
Nodes (13): auto_recharge_configs, invoice_line_items, invoices, invoices_page, payment_methods, payment_methods_one_default, pricing_rates, wallet_balances (+5 more)

### Community 205 - "db/migrations/00012_developer (+2 files)"
Cohesion: 0.19
Nodes (13): api_keys, api_keys_hash, api_keys_page, ip_allowlist, ip_allowlist_tenant, resolve_api_key(), webhook_endpoints, webhook_endpoints_tenant (+5 more)

### Community 206 - "internal/gen/api/control.gen #13"
Cohesion: 0.17
Nodes (4): ApprovalQueueSenderItem_VoiceVerification, SenderId_VoiceVerification, VoiceVerification, VoiceVerificationStatus

### Community 207 - "internal/gen/api/control.gen (+1 files) #90"
Cohesion: 0.18
Nodes (5): ApproveRcsAgent200JSONResponse, ApproveRcsAgent404JSONResponse, ApproveRcsAgent409JSONResponse, ApproveRcsAgentRequestObject, ApproveRcsAgentResponseObject

### Community 208 - "internal/gen/api/control.gen #14"
Cohesion: 0.17
Nodes (4): CreateTemplateJSONBody_DltCategory, DltCategory, Template_DltCategory, UpdateTemplateRequest

### Community 209 - "internal/gen/api/control.gen (+2 files) #21"
Cohesion: 0.23
Nodes (5): GetVerifyAnalytics200JSONResponse, GetVerifyAnalytics404JSONResponse, GetVerifyAnalyticsParams, GetVerifyAnalyticsRequestObject, GetVerifyAnalyticsResponseObject

### Community 210 - "internal/gen/api/control.gen #15"
Cohesion: 0.13
Nodes (6): RegisterTemplateWithCarrier401JSONResponse, RegisterTemplateWithCarrier403JSONResponse, RegisterTemplateWithCarrier404JSONResponse, RegisterTemplateWithCarrier409JSONResponse, RegisterTemplateWithCarrier502JSONResponse, RegisterTemplateWithCarrier503JSONResponse

### Community 211 - "internal/connector/whatsapp"
Cohesion: 0.20
Nodes (3): FakeWhatsApp, WhatsAppAccount, WhatsAppProvider

### Community 212 - "internal/connector/rcs_google"
Cohesion: 0.24
Nodes (4): GoogleRBM, serviceAccount, parseServiceAccount(), signJWT()

### Community 213 - "internal/sending/send_journal"
Cohesion: 0.24
Nodes (3): journalSegment, journalWrite, SendJournal

### Community 214 - "internal/gen/api/control.gen (+1 files) #91"
Cohesion: 0.20
Nodes (5): DisableMfa204Response, DisableMfa401JSONResponse, DisableMfaJSONRequestBody, DisableMfaRequestObject, DisableMfaResponseObject

### Community 215 - "internal/gen/api/control.gen (+1 files) #92"
Cohesion: 0.23
Nodes (5): GetLinkStats200JSONResponse, GetLinkStats422JSONResponse, GetLinkStatsParams, GetLinkStatsRequestObject, GetLinkStatsResponseObject

### Community 216 - "internal/gen/api/control.gen (+1 files) #93"
Cohesion: 0.23
Nodes (5): GetOperatorUsage200JSONResponse, GetOperatorUsage401JSONResponse, GetOperatorUsageParams, GetOperatorUsageRequestObject, GetOperatorUsageResponseObject

### Community 217 - "internal/gen/api/control.gen (+1 files) #94"
Cohesion: 0.23
Nodes (5): GetPublicBranding200JSONResponse, GetPublicBranding404JSONResponse, GetPublicBrandingParams, GetPublicBrandingRequestObject, GetPublicBrandingResponseObject

### Community 218 - "internal/gen/api/control.gen (+1 files) #95"
Cohesion: 0.23
Nodes (5): GetUsage200JSONResponse, GetUsage401JSONResponse, GetUsageParams, GetUsageRequestObject, GetUsageResponseObject

### Community 219 - "internal/gen/api/control.gen (+1 files) #96"
Cohesion: 0.23
Nodes (5): ListLinkClicks200JSONResponse, ListLinkClicks422JSONResponse, ListLinkClicksParams, ListLinkClicksRequestObject, ListLinkClicksResponseObject

### Community 220 - "internal/gen/api/control.gen (+1 files) #97"
Cohesion: 0.23
Nodes (5): ListLinkDomains200JSONResponse, ListLinkDomains422JSONResponse, ListLinkDomainsParams, ListLinkDomainsRequestObject, ListLinkDomainsResponseObject

### Community 221 - "internal/gen/api/control.gen (+1 files) #98"
Cohesion: 0.23
Nodes (5): ListMessages200JSONResponse, ListMessages422JSONResponse, ListMessagesParams, ListMessagesRequestObject, ListMessagesResponseObject

### Community 222 - "internal/gen/api/control.gen (+1 files) #99"
Cohesion: 0.23
Nodes (5): ListRcsAgents200JSONResponse, ListRcsAgents422JSONResponse, ListRcsAgentsParams, ListRcsAgentsRequestObject, ListRcsAgentsResponseObject

### Community 223 - "internal/gen/api/control.gen (+1 files) #100"
Cohesion: 0.23
Nodes (5): ListSenderIds200JSONResponse, ListSenderIds422JSONResponse, ListSenderIdsParams, ListSenderIdsRequestObject, ListSenderIdsResponseObject

### Community 224 - "internal/gen/api/control.gen (+2 files) #22"
Cohesion: 0.23
Nodes (4): ListWalletBalances200JSONResponse, ListWalletBalances401JSONResponse, ListWalletBalancesRequestObject, ListWalletBalancesResponseObject

### Community 225 - "internal/gen/api/control.gen #16"
Cohesion: 0.19
Nodes (3): Message_ErrorClass, MessageErrorClass, MessageLogEntry_ErrorClass

### Community 226 - "internal/gen/api/control.gen (+1 files) #101"
Cohesion: 0.20
Nodes (5): OperatorVerifyMfa200JSONResponse, OperatorVerifyMfa401JSONResponse, OperatorVerifyMfaJSONRequestBody, OperatorVerifyMfaRequestObject, OperatorVerifyMfaResponseObject

### Community 228 - "scripts/field-coverage"
Cohesion: 0.24
Nodes (6): declared_fields(), login(), main(), operator_login(), request(), rows_of()

### Community 229 - "internal/gen/api/control.gen #17"
Cohesion: 0.21
Nodes (3): CreateTemplateJSONBody_EmailContent, EmailContent, Template_EmailContent

### Community 230 - "internal/gen/api/control.gen (+1 files) #102"
Cohesion: 0.22
Nodes (4): GetRegistration200JSONResponse, GetRegistration404JSONResponse, GetRegistrationRequestObject, GetRegistrationResponseObject

### Community 231 - "internal/gen/api/control.gen (+1 files) #103"
Cohesion: 0.22
Nodes (4): GetSenderId200JSONResponse, GetSenderId404JSONResponse, GetSenderIdRequestObject, GetSenderIdResponseObject

### Community 232 - "internal/gen/api/control.gen (+1 files) #104"
Cohesion: 0.26
Nodes (5): ListOperatorMessagesParams, ListOperatorMessagesParamsSource, ListOperatorMessagesParamsStatus, ListOperatorMessagesRequestObject, ListOperatorMessagesResponseObject

### Community 233 - "internal/gen/api/control.gen #18"
Cohesion: 0.21
Nodes (3): MediaAsset, RcsAgent_HeroImage, RcsAgent_Logo

### Community 234 - "internal/gen/api/control.gen #19"
Cohesion: 0.21
Nodes (3): OperatorCampaign_CreatedBy, OperatorCampaignOverview_CreatedBy, OperatorAuthor

### Community 235 - "internal/gen/api/control.gen #20"
Cohesion: 0.15
Nodes (6): RecordTenantPayment201JSONResponse, RecordTenantPayment401JSONResponse, RecordTenantPayment403JSONResponse, RecordTenantPayment404JSONResponse, RecordTenantPayment409JSONResponse, RecordTenantPayment422JSONResponse

### Community 236 - "scripts/gen-api-reference"
Cohesion: 0.22
Nodes (5): auth_for(), fields_table(), ref_name(), route_key(), type_of()

### Community 237 - "internal/platform/resilience/resilience_test (+2 files)"
Cohesion: 0.26
Nodes (9): Retry(), runOnce(), Supervise(), TestAPanickingWorkerDoesNotKillTheProcess(), TestRetryGivesUpAndReturnsTheLastError(), TestRetryStopsAtTheFirstSuccess(), TestRetryStopsWhenTheContextIsCancelled(), TestSuperviseReportsPanicsToTheCaller() (+1 more)

### Community 239 - "internal/domain/compliance/regime_test (+1 files)"
Cohesion: 0.15
Nodes (13): For(), MissingRequired(), contains(), TestEveryRegistrationObjectDeclaresUsableFields(), TestIndiaHasItsFiveRegistrationObjects(), TestIndiaRejectsShortenedCtaUrls(), TestIndiaTelemarketerMappingSitsBetweenTheEntityAndTheHeader(), TestObjectLookupFailsForAnUnknownKey() (+5 more)

### Community 240 - "internal/domain/whatsapp/definition (+2 files)"
Cohesion: 0.22
Nodes (9): ParseVariables(), TestParseVariables(), TestParseVariablesNeverReturnsNil(), filled(), validateButtons(), button, component, Definition (+1 more)

### Community 241 - "internal/platform/s3put/s3put (+1 files)"
Cohesion: 0.23
Nodes (10): Authorization(), escapePath(), hmacSHA256(), sha256Hex(), summarise(), TestADestinationThatCouldNotBeS3IsRefused(), TestPutSendsASignedRequestToTheRightObject(), TestTheSignerMatchesAWSsPublishedPutObjectExample() (+2 more)

### Community 242 - "internal/gen/api/control.gen (+2 files) #23"
Cohesion: 0.26
Nodes (4): DataRetentionSettings, DataRetentionSettingsMessageLogRetentionDays, GetDataRetentionRequestObject, GetDataRetentionResponseObject

### Community 243 - "internal/connector/domain_check (+1 files)"
Cohesion: 0.23
Nodes (3): fakeDomains, DomainChecker, NetDomainChecker

### Community 244 - "internal/gen/api/control.gen (+2 files) #24"
Cohesion: 0.27
Nodes (3): ListRegistrations200JSONResponse, ListRegistrationsRequestObject, ListRegistrationsResponseObject

### Community 246 - "deploy/docker-compose #1"
Cohesion: 0.17
Nodes (12): build, container_name, env_file, environment, image, ports, restart, stop_grace_period (+4 more)

### Community 247 - "internal/domain/billing/segments_test (+2 files)"
Cohesion: 0.23
Nodes (12): TestAWrittenVariableIsNotChargedAsText(), TestSegmentBoundsMeasuresSubstitutedTextAtBothEnds(), IsGSM7(), SegmentBounds(), SegmentCount(), Segments(), TestASingleNonGSM7CharacterReEncodesTheWholeMessage(), TestEmojiCostTwoUnitsEach() (+4 more)

### Community 248 - "internal/domain/verify/verify_test (+1 files)"
Cohesion: 0.26
Nodes (11): CodeMatches(), GenerateCode(), HashCode(), TestCodesAreNotRepeated(), TestCodesKeepLeadingZeros(), TestDevCodeMatchesConfiguredLength(), TestDevCodeOnlyWhenAsked(), TestGeneratedCodesHaveTheRequestedLengthAndAreNumeric() (+3 more)

### Community 249 - "internal/sending/receipt_log"
Cohesion: 0.39
Nodes (4): OpenReceiptLog(), loggedReceipt, ReceiptLog, receiptSegment

### Community 250 - "scripts/enum-check"
Cohesion: 0.29
Nodes (7): check(), enums_by_field(), refs_of(), walk(), get(), main(), post()

### Community 251 - "internal/gen/api/control.gen (+1 files) #105"
Cohesion: 0.33
Nodes (4): CampaignRecipientState, ListCampaignRecipientsParams, ListCampaignRecipientsRequestObject, ListCampaignRecipientsResponseObject

### Community 252 - "internal/gen/api/control.gen #21"
Cohesion: 0.18
Nodes (5): CreateRateOverride201JSONResponse, CreateRateOverride401JSONResponse, CreateRateOverride403JSONResponse, CreateRateOverride404JSONResponse, CreateRateOverride422JSONResponse

### Community 253 - "internal/gen/api/control.gen #22"
Cohesion: 0.18
Nodes (5): CreateVerification201JSONResponse, CreateVerification403JSONResponse, CreateVerification404JSONResponse, CreateVerification409JSONResponse, CreateVerification422JSONResponse

### Community 254 - "internal/gen/api/control.gen #23"
Cohesion: 0.18
Nodes (5): DeleteConnection204Response, DeleteConnection401JSONResponse, DeleteConnection404JSONResponse, DeleteConnection409JSONResponse, DeleteConnection422JSONResponse

### Community 255 - "internal/gen/api/control.gen (+1 files) #106"
Cohesion: 0.27
Nodes (3): GetOperatorChannelsRequestObject, GetOperatorChannelsResponseObject, ServerInterfaceWrapper

### Community 256 - "internal/gen/api/control.gen (+1 files) #107"
Cohesion: 0.33
Nodes (4): ListTenantInvoicesParams, ListTenantInvoicesParamsStatus, ListTenantInvoicesRequestObject, ListTenantInvoicesResponseObject

### Community 257 - "internal/gen/api/control.gen #24"
Cohesion: 0.18
Nodes (5): PutCampaignDrip200JSONResponse, PutCampaignDrip403JSONResponse, PutCampaignDrip404JSONResponse, PutCampaignDrip409JSONResponse, PutCampaignDrip422JSONResponse

### Community 258 - "internal/gen/api/control.gen #25"
Cohesion: 0.18
Nodes (5): ReinstateTenant200JSONResponse, ReinstateTenant401JSONResponse, ReinstateTenant403JSONResponse, ReinstateTenant404JSONResponse, ReinstateTenant422JSONResponse

### Community 259 - "internal/gen/api/control.gen (+1 files) #108"
Cohesion: 0.27
Nodes (3): RemoveIpAllowlistEntryRequestObject, RemoveIpAllowlistEntryResponseObject, Unimplemented

### Community 260 - "internal/gen/api/control.gen #26"
Cohesion: 0.18
Nodes (5): RemoveTeamMember204Response, RemoveTeamMember401JSONResponse, RemoveTeamMember403JSONResponse, RemoveTeamMember404JSONResponse, RemoveTeamMember422JSONResponse

### Community 261 - "internal/gen/api/control.gen #27"
Cohesion: 0.18
Nodes (5): ResumeCampaign200JSONResponse, ResumeCampaign401JSONResponse, ResumeCampaign404JSONResponse, ResumeCampaign409JSONResponse, ResumeCampaign422JSONResponse

### Community 262 - "internal/gen/api/control.gen #28"
Cohesion: 0.18
Nodes (5): SetTenantCreditLimit200JSONResponse, SetTenantCreditLimit401JSONResponse, SetTenantCreditLimit403JSONResponse, SetTenantCreditLimit404JSONResponse, SetTenantCreditLimit422JSONResponse

### Community 263 - "internal/gen/api/control.gen #29"
Cohesion: 0.18
Nodes (5): SuspendTenant200JSONResponse, SuspendTenant401JSONResponse, SuspendTenant403JSONResponse, SuspendTenant404JSONResponse, SuspendTenant422JSONResponse

### Community 264 - "internal/gen/api/control.gen #30"
Cohesion: 0.18
Nodes (5): UpdateVerifyService200JSONResponse, UpdateVerifyService403JSONResponse, UpdateVerifyService404JSONResponse, UpdateVerifyService409JSONResponse, UpdateVerifyService422JSONResponse

### Community 265 - "deploy/docker-compose #2"
Cohesion: 0.18
Nodes (11): POSTGRES_PASSWORD, POSTGRES_USER, command, container_name, environment, image, ports, restart (+3 more)

### Community 266 - "internal/domain/failures/failures"
Cohesion: 0.42
Nodes (7): Context, Failure, Rule, answer(), receiptErrCode(), Resolve(), trimZeros()

### Community 267 - "internal/sending/cap_cut_test (+1 files)"
Cohesion: 0.35
Nodes (11): chooseUnderCap(), contactAt(), plain(), TestAFullShareCarriesEveryone(), TestAZeroShareStillCarriesTheExempt(), TestSeventyPercentOfAHundredIsSeventy(), TestTheExemptAreCarriedAndCountTowardTheCap(), TestTheExemptGoEvenWhenTheyExceedTheCap() (+3 more)

### Community 268 - "internal/api/exports (+1 files)"
Cohesion: 0.29
Nodes (5): accountInvoicesCSV, auditLogCSV, csvDownload, invoicesCSV, userActivityCSV

### Community 269 - "internal/gen/api/control.gen (+1 files) #109"
Cohesion: 0.27
Nodes (4): CarrierTemplateRegistration, CarrierTemplateRegistrationStatus, Template_CarrierRegistration, carrierRegistrationResponse()

### Community 270 - "internal/gen/api/control.gen (+2 files) #25"
Cohesion: 0.33
Nodes (3): ConfirmVerificationEmailJSONRequestBody, ConfirmVerificationEmailRequestObject, ConfirmVerificationEmailResponseObject

### Community 271 - "internal/gen/api/control.gen (+2 files) #26"
Cohesion: 0.40
Nodes (3): GetRateLimitParams, GetRateLimitRequestObject, GetRateLimitResponseObject

### Community 272 - "internal/gen/api/control.gen (+2 files) #27"
Cohesion: 0.40
Nodes (3): ListIpAllowlistParams, ListIpAllowlistRequestObject, ListIpAllowlistResponseObject

### Community 273 - "internal/gen/api/control.gen (+2 files) #28"
Cohesion: 0.33
Nodes (3): ResetPasswordJSONRequestBody, ResetPasswordRequestObject, ResetPasswordResponseObject

### Community 274 - "internal/api/route_update_test (+1 files)"
Cohesion: 0.27
Nodes (10): routeBodyShape, routeBody(), TestARouteNamingAConnectionThatDoesNotExistIsRefused(), TestASecondRouteWithTheSameLabelInACorridorIsRefused(), assertRouteUnchanged(), seedRouteForUpdate(), TestACostThatIsNotAWholeNonNegativeNumberIsRefused(), TestARoutesCostIsChangedInPlaceAndNothingElseMoves() (+2 more)

### Community 275 - "internal/gen/api/control.gen (+1 files) #110"
Cohesion: 0.38
Nodes (4): SendMessageJSONRequestBody, SendMessageParams, SendMessageRequestObject, SendMessageResponseObject

### Community 276 - "internal/gen/api/control.gen (+1 files) #111"
Cohesion: 0.27
Nodes (4): SetDefaultPaymentMethod200JSONResponse, SetDefaultPaymentMethod401JSONResponse, SetDefaultPaymentMethod403JSONResponse, SetDefaultPaymentMethod404JSONResponse

### Community 277 - "internal/gen/api/control.gen (+1 files) #112"
Cohesion: 0.27
Nodes (4): UnarchiveJourney200JSONResponse, UnarchiveJourney401JSONResponse, UnarchiveJourney404JSONResponse, UnarchiveJourney422JSONResponse

### Community 278 - "db/migrations/00070_short_links (+1 files)"
Cohesion: 0.33
Nodes (8): link_clicks, link_clicks_code, link_clicks_tenant_time, short_links, short_links_campaign, short_links_tenant, short_links_campaign_recipient, short_links_campaign_recipient_lookup

### Community 279 - "deploy/docker-compose #3"
Cohesion: 0.20
Nodes (10): container_name, image, ports, restart, ulimits, volumes, hard, soft (+2 more)

### Community 280 - "internal/domain/rcs/brand (+1 files)"
Cohesion: 0.31
Nodes (7): channel(), CheckPrimaryColor(), contrastAgainstWhite(), parseHexColor(), TestAColourThatIsNotAColourSaysSo(), TestAPaleBrandColourIsRefusedAndAStrongOneIsNot(), TestTheNameLimitCountsCharactersNotBytes()

### Community 281 - "oapi-codegen"
Cohesion: 0.20
Nodes (9): generate, chi-server, embedded-spec, models, strict-server, output, output-options, skip-prune (+1 more)

### Community 282 - "internal/gen/api/control.gen (+1 files) #113"
Cohesion: 0.36
Nodes (3): AddIpAllowlistEntryJSONRequestBody, AddIpAllowlistEntryRequestObject, AddIpAllowlistEntryResponseObject

### Community 283 - "internal/gen/api/control.gen (+1 files) #114"
Cohesion: 0.36
Nodes (3): AddSuppressionsJSONRequestBody, AddSuppressionsRequestObject, AddSuppressionsResponseObject

### Community 284 - "internal/gen/api/control.gen #31"
Cohesion: 0.22
Nodes (4): ApproveRegistrationItem200JSONResponse, ApproveRegistrationItem401JSONResponse, ApproveRegistrationItem404JSONResponse, ApproveRegistrationItem422JSONResponse

### Community 285 - "internal/gen/api/control.gen #32"
Cohesion: 0.22
Nodes (4): ChangePassword204Response, ChangePassword401JSONResponse, ChangePassword403JSONResponse, ChangePassword422JSONResponse

### Community 286 - "internal/gen/api/control.gen (+1 files) #115"
Cohesion: 0.36
Nodes (3): ChangePasswordJSONRequestBody, ChangePasswordRequestObject, ChangePasswordResponseObject

### Community 287 - "internal/gen/api/control.gen (+1 files) #116"
Cohesion: 0.36
Nodes (3): CheckRcsCapabilitiesJSONRequestBody, CheckRcsCapabilitiesRequestObject, CheckRcsCapabilitiesResponseObject

### Community 288 - "internal/api/client_info (+2 files)"
Cohesion: 0.22
Nodes (9): clientInfo, majorVersion(), parseBrowser(), parseOS(), parseUserAgent(), TestParseUserAgentPicksTheMostSpecificBrowser(), TestWithClientInfoReachesTheHandler(), withClientInfo() (+1 more)

### Community 289 - "internal/gen/api/control.gen #33"
Cohesion: 0.22
Nodes (4): CreateFailureReason201JSONResponse, CreateFailureReason401JSONResponse, CreateFailureReason409JSONResponse, CreateFailureReason422JSONResponse

### Community 290 - "internal/gen/api/control.gen (+1 files) #117"
Cohesion: 0.36
Nodes (3): CreateFailureReasonJSONRequestBody, CreateFailureReasonRequestObject, CreateFailureReasonResponseObject

### Community 291 - "internal/gen/api/control.gen (+1 files) #118"
Cohesion: 0.36
Nodes (3): CreateRateOverrideJSONRequestBody, CreateRateOverrideRequestObject, CreateRateOverrideResponseObject

### Community 292 - "internal/gen/api/control.gen (+1 files) #119"
Cohesion: 0.36
Nodes (3): CreateRcsAgentJSONRequestBody, CreateRcsAgentRequestObject, CreateRcsAgentResponseObject

### Community 293 - "internal/gen/api/control.gen #34"
Cohesion: 0.22
Nodes (4): CreateRegistration201JSONResponse, CreateRegistration403JSONResponse, CreateRegistration409JSONResponse, CreateRegistration422JSONResponse

### Community 294 - "internal/gen/api/control.gen (+1 files) #120"
Cohesion: 0.36
Nodes (3): CreateRegistrationJSONRequestBody, CreateRegistrationRequestObject, CreateRegistrationResponseObject

### Community 295 - "internal/gen/api/control.gen #35"
Cohesion: 0.22
Nodes (4): CreateRoute201JSONResponse, CreateRoute401JSONResponse, CreateRoute409JSONResponse, CreateRoute422JSONResponse

### Community 296 - "internal/gen/api/control.gen (+1 files) #121"
Cohesion: 0.36
Nodes (3): CreateRouteJSONRequestBody, CreateRouteRequestObject, CreateRouteResponseObject

### Community 297 - "internal/gen/api/control.gen (+1 files) #122"
Cohesion: 0.36
Nodes (3): CreateScheduledReportJSONRequestBody, CreateScheduledReportRequestObject, CreateScheduledReportResponseObject

### Community 298 - "internal/gen/api/control.gen (+1 files) #123"
Cohesion: 0.36
Nodes (3): CreateSupportTicketJSONRequestBody, CreateSupportTicketRequestObject, CreateSupportTicketResponseObject

### Community 299 - "internal/gen/api/control.gen (+1 files) #124"
Cohesion: 0.36
Nodes (3): CreditTenantWalletJSONRequestBody, CreditTenantWalletRequestObject, CreditTenantWalletResponseObject

### Community 300 - "internal/gen/api/control.gen #36"
Cohesion: 0.22
Nodes (4): DeleteSenderId204Response, DeleteSenderId401JSONResponse, DeleteSenderId404JSONResponse, DeleteSenderId409JSONResponse

### Community 301 - "internal/gen/api/control.gen #37"
Cohesion: 0.22
Nodes (4): DisableConnection200JSONResponse, DisableConnection401JSONResponse, DisableConnection404JSONResponse, DisableConnection422JSONResponse

### Community 302 - "internal/gen/api/control.gen #38"
Cohesion: 0.22
Nodes (4): DisableRoute200JSONResponse, DisableRoute401JSONResponse, DisableRoute404JSONResponse, DisableRoute422JSONResponse

### Community 303 - "internal/gen/api/control.gen #39"
Cohesion: 0.22
Nodes (4): EnableConnection200JSONResponse, EnableConnection401JSONResponse, EnableConnection404JSONResponse, EnableConnection422JSONResponse

### Community 304 - "internal/gen/api/control.gen #40"
Cohesion: 0.22
Nodes (4): EnableRoute200JSONResponse, EnableRoute401JSONResponse, EnableRoute404JSONResponse, EnableRoute422JSONResponse

### Community 305 - "internal/gen/api/control.gen (+1 files) #125"
Cohesion: 0.44
Nodes (3): ExportOperatorMessagesParams, ExportOperatorMessagesRequestObject, ExportOperatorMessagesResponseObject

### Community 306 - "internal/gen/api/control.gen (+1 files) #126"
Cohesion: 0.44
Nodes (3): ExportUserActivityParams, ExportUserActivityRequestObject, ExportUserActivityResponseObject

### Community 307 - "internal/gen/api/control.gen #41"
Cohesion: 0.22
Nodes (4): FlagTenantForAbuse200JSONResponse, FlagTenantForAbuse401JSONResponse, FlagTenantForAbuse404JSONResponse, FlagTenantForAbuse422JSONResponse

### Community 308 - "internal/gen/api/control.gen (+1 files) #127"
Cohesion: 0.36
Nodes (3): FlagTenantForAbuseJSONRequestBody, FlagTenantForAbuseRequestObject, FlagTenantForAbuseResponseObject

### Community 309 - "internal/gen/api/control.gen (+1 files) #128"
Cohesion: 0.44
Nodes (3): GetConnectionsParams, GetConnectionsRequestObject, GetConnectionsResponseObject

### Community 310 - "internal/gen/api/control.gen #42"
Cohesion: 0.22
Nodes (4): GetInvoice200JSONResponse, GetInvoice401JSONResponse, GetInvoice403JSONResponse, GetInvoice404JSONResponse

### Community 311 - "internal/gen/api/control.gen (+1 files) #129"
Cohesion: 0.44
Nodes (3): GetOperatorMarginParams, GetOperatorMarginRequestObject, GetOperatorMarginResponseObject

### Community 312 - "internal/gen/api/control.gen (+1 files) #130"
Cohesion: 0.44
Nodes (3): GetRoutesParams, GetRoutesRequestObject, GetRoutesResponseObject

### Community 313 - "internal/gen/api/control.gen (+1 files) #131"
Cohesion: 0.44
Nodes (3): GetTenantsParams, GetTenantsRequestObject, GetTenantsResponseObject

### Community 314 - "internal/gen/api/control.gen #43"
Cohesion: 0.22
Nodes (4): LaunchRcsAgentOnCarrier200JSONResponse, LaunchRcsAgentOnCarrier404JSONResponse, LaunchRcsAgentOnCarrier409JSONResponse, LaunchRcsAgentOnCarrier422JSONResponse

### Community 315 - "internal/gen/api/control.gen (+1 files) #132"
Cohesion: 0.36
Nodes (3): LaunchRcsAgentOnCarrierJSONRequestBody, LaunchRcsAgentOnCarrierRequestObject, LaunchRcsAgentOnCarrierResponseObject

### Community 317 - "internal/gen/api/control.gen (+1 files) #133"
Cohesion: 0.44
Nodes (3): ListCampaignsParams, ListCampaignsRequestObject, ListCampaignsResponseObject

### Community 318 - "internal/gen/api/control.gen (+1 files) #134"
Cohesion: 0.44
Nodes (3): ListConversationsParams, ListConversationsRequestObject, ListConversationsResponseObject

### Community 319 - "internal/gen/api/control.gen (+1 files) #135"
Cohesion: 0.44
Nodes (3): ListJourneysParams, ListJourneysRequestObject, ListJourneysResponseObject

### Community 321 - "internal/gen/api/control.gen (+1 files) #136"
Cohesion: 0.44
Nodes (3): ListShortLinksParams, ListShortLinksRequestObject, ListShortLinksResponseObject

### Community 322 - "internal/gen/api/control.gen (+1 files) #137"
Cohesion: 0.44
Nodes (3): ListSuppressionsParams, ListSuppressionsRequestObject, ListSuppressionsResponseObject

### Community 323 - "internal/gen/api/control.gen (+1 files) #138"
Cohesion: 0.44
Nodes (3): ListTemplatesParams, ListTemplatesRequestObject, ListTemplatesResponseObject

### Community 324 - "internal/gen/api/control.gen #44"
Cohesion: 0.22
Nodes (4): ListTenantInvoices200JSONResponse, ListTenantInvoices401JSONResponse, ListTenantInvoices404JSONResponse, ListTenantInvoices422JSONResponse

### Community 325 - "internal/gen/api/control.gen (+1 files) #139"
Cohesion: 0.44
Nodes (3): ListWebhookEndpointsParams, ListWebhookEndpointsRequestObject, ListWebhookEndpointsResponseObject

### Community 326 - "internal/gen/api/control.gen (+1 files) #140"
Cohesion: 0.36
Nodes (3): LoginJSONRequestBody, LoginRequestObject, LoginResponseObject

### Community 327 - "internal/gen/api/control.gen #45"
Cohesion: 0.22
Nodes (4): LookupNumbers200JSONResponse, LookupNumbers403JSONResponse, LookupNumbers409JSONResponse, LookupNumbers422JSONResponse

### Community 328 - "internal/gen/api/control.gen (+1 files) #141"
Cohesion: 0.36
Nodes (3): LookupNumbersJSONRequestBody, LookupNumbersRequestObject, LookupNumbersResponseObject

### Community 329 - "internal/gen/api/control.gen #46"
Cohesion: 0.22
Nodes (4): MoveRouteDown200JSONResponse, MoveRouteDown401JSONResponse, MoveRouteDown404JSONResponse, MoveRouteDown422JSONResponse

### Community 330 - "internal/gen/api/control.gen #47"
Cohesion: 0.22
Nodes (4): MoveRouteUp200JSONResponse, MoveRouteUp401JSONResponse, MoveRouteUp404JSONResponse, MoveRouteUp422JSONResponse

### Community 331 - "internal/gen/api/control.gen (+1 files) #142"
Cohesion: 0.36
Nodes (3): OperatorConfirmMfaJSONRequestBody, OperatorConfirmMfaRequestObject, OperatorConfirmMfaResponseObject

### Community 332 - "internal/gen/api/control.gen (+1 files) #143"
Cohesion: 0.36
Nodes (3): OperatorDisableMfaJSONRequestBody, OperatorDisableMfaRequestObject, OperatorDisableMfaResponseObject

### Community 333 - "internal/gen/api/control.gen (+1 files) #144"
Cohesion: 0.36
Nodes (3): OperatorLoginJSONRequestBody, OperatorLoginRequestObject, OperatorLoginResponseObject

### Community 335 - "internal/gen/api/control.gen (+1 files) #145"
Cohesion: 0.36
Nodes (3): PutCampaignDripJSONRequestBody, PutCampaignDripRequestObject, PutCampaignDripResponseObject

### Community 336 - "internal/gen/api/control.gen (+1 files) #146"
Cohesion: 0.36
Nodes (3): PutReportS3JSONRequestBody, PutReportS3RequestObject, PutReportS3ResponseObject

### Community 337 - "internal/gen/api/control.gen #48"
Cohesion: 0.28
Nodes (3): RcsAgent_Verification, RcsAgentVerification, RcsAgentVerificationStatus

### Community 338 - "internal/gen/api/control.gen (+1 files) #147"
Cohesion: 0.36
Nodes (3): RegisterTemplateWithCarrierJSONRequestBody, RegisterTemplateWithCarrierRequestObject, RegisterTemplateWithCarrierResponseObject

### Community 339 - "internal/gen/api/control.gen #49"
Cohesion: 0.22
Nodes (4): RejectRcsAgent200JSONResponse, RejectRcsAgent404JSONResponse, RejectRcsAgent409JSONResponse, RejectRcsAgent422JSONResponse

### Community 340 - "internal/gen/api/control.gen #50"
Cohesion: 0.22
Nodes (4): RemovePaymentMethod204Response, RemovePaymentMethod401JSONResponse, RemovePaymentMethod403JSONResponse, RemovePaymentMethod404JSONResponse

### Community 341 - "internal/gen/api/control.gen #51"
Cohesion: 0.22
Nodes (4): RemoveRateOverride204Response, RemoveRateOverride401JSONResponse, RemoveRateOverride403JSONResponse, RemoveRateOverride404JSONResponse

### Community 342 - "internal/gen/api/control.gen (+1 files) #148"
Cohesion: 0.36
Nodes (3): RequestPasswordResetJSONRequestBody, RequestPasswordResetRequestObject, RequestPasswordResetResponseObject

### Community 343 - "internal/gen/api/control.gen #52"
Cohesion: 0.22
Nodes (4): RevokeSession204Response, RevokeSession401JSONResponse, RevokeSession403JSONResponse, RevokeSession404JSONResponse

### Community 344 - "internal/api/connection_protocol (+3 files)"
Cohesion: 0.28
Nodes (7): SmppNpi, SmppProtocol, effectiveProtocol(), storedProtocol(), validateProtocol(), wireProtocol(), SMPPAddr()

### Community 345 - "internal/sending/send_journal_internal_test (+2 files)"
Cohesion: 0.33
Nodes (7): journalBatch(), openJournal(), TestTheJournalBoundsTheBatchesInFlight(), TestTheJournalNeverStoresAOneTimeCode(), TestTheJournalReplaysOnlyUnfinishedBatches(), OpenSendJournal(), RecoveredBatch

### Community 346 - "internal/gen/api/control.gen (+1 files) #149"
Cohesion: 0.36
Nodes (3): UpdateMeJSONRequestBody, UpdateMeRequestObject, UpdateMeResponseObject

### Community 347 - "internal/gen/api/control.gen (+1 files) #150"
Cohesion: 0.36
Nodes (3): UpdateScheduledReportJSONRequestBody, UpdateScheduledReportRequestObject, UpdateScheduledReportResponseObject

### Community 348 - "internal/gen/api/control.gen (+1 files) #151"
Cohesion: 0.36
Nodes (3): UpdateTenantJSONRequestBody, UpdateTenantRequestObject, UpdateTenantResponseObject

### Community 349 - "internal/gen/api/control.gen (+1 files) #152"
Cohesion: 0.36
Nodes (3): UpdateVerifyServiceJSONRequestBody, UpdateVerifyServiceRequestObject, UpdateVerifyServiceResponseObject

### Community 350 - "internal/gen/api/control.gen #53"
Cohesion: 0.22
Nodes (4): SetTenantChannel200JSONResponse, SetTenantChannel401JSONResponse, SetTenantChannel404JSONResponse, SetTenantChannel422JSONResponse

### Community 351 - "internal/gen/api/control.gen #54"
Cohesion: 0.22
Nodes (4): VerifyWaSetup200JSONResponse, VerifyWaSetup401JSONResponse, VerifyWaSetup404JSONResponse, VerifyWaSetup409JSONResponse

### Community 352 - "db/migrations/00014_support_inbox"
Cohesion: 0.39
Nodes (8): conversation_messages, conversation_messages_thread, conversations, conversations_page, support_messages, support_messages_thread, support_tickets, support_tickets_page

### Community 353 - "db/migrations/00045_rcs_agents (+1 files)"
Cohesion: 0.36
Nodes (7): media_assets, media_assets_tenant, rcs_agent_carrier_launches, rcs_agents, rcs_agents_tenant, rcs_launch_agent, rcs_launch_carrier_identity

### Community 354 - "deploy/docker-compose #4"
Cohesion: 0.47
Nodes (9): healthcheck, healthcheck, interval, retries, start_period, test, timeout, healthcheck (+1 more)

### Community 355 - "internal/platform/secrets/secrets_test (+2 files)"
Cohesion: 0.42
Nodes (8): testSecretsBox(), NewBox(), TestAKeyOfTheWrongSizeIsRejected(), TestARoundTripRecoversThePlaintext(), TestATamperedCiphertextIsRefused(), testKey(), TestTheSameValueEncryptsDifferentlyEachTime(), TestWithoutAKeyEncryptionRefuses()

### Community 356 - "internal/mailer/mailer (+1 files)"
Cohesion: 0.33
Nodes (4): TestSendPostsAuthorisedJSON(), TestSendSurfacesProviderError(), TestSendWithoutAPIKeyDoesNotCallResend(), Mailer

### Community 357 - "internal/store/analytics_detail"
Cohesion: 0.28
Nodes (8): ms(), QueryErrorBreakdown(), QueryLatency(), DetailFilter, ErrorRow, ErrorTotals, LatencyBucket, LatencyRow

### Community 360 - "internal/sending/campaign (+1 files)"
Cohesion: 0.25
Nodes (3): campaignRunner, newPagePipeline(), pagePipeline

### Community 401 - "internal/gen/api/control.gen #55"
Cohesion: 0.25
Nodes (5): LinkDomain, LinkDomainDnsRecordsStatus, LinkDomainDnsRecordsType, LinkDomainPage, LinkDomainStatus

### Community 430 - "internal/api/media (+1 files)"
Cohesion: 0.36
Nodes (3): ctx(), outlivesItsLink(), ParseExpires()

### Community 438 - "cmd/loadtest/api_latency (+1 files)"
Cohesion: 0.36
Nodes (4): apiNumber(), measureAPILatency(), ms(), quantiles()

### Community 439 - "db/migrations/00056_postpaid_credit_on_account"
Cohesion: 0.43
Nodes (7): account_invoices, account_invoices_number, account_invoices_reference, account_invoices_settlement, tenant_payments, tenant_payments_receipt, tenant_payments_reference

### Community 440 - "deploy/docker-compose #5"
Cohesion: 0.25
Nodes (8): deploy, deploy, resources, cpus, memory, deploy, deploy, limits

### Community 441 - "deploy/docker-compose #6"
Cohesion: 0.36
Nodes (8): logging, logging, driver, options, max-file, max-size, logging, logging

### Community 443 - "internal/domain/failures/failures_test"
Cohesion: 0.29
Nodes (6): TestAnOperatorReceiptRuleMatchesTheErrValue(), TestAnUnknownCodeIsUnmappedAndKeepsTheRawCode(), TestContextSaysWhichSourceAFailureCameFrom(), TestOurOwnRefusalCarriesNoProviderCode(), TestResolutionOrder(), text()

### Community 444 - "scripts/local-stack"
Cohesion: 0.43
Nodes (7): compose(), migrate(), PATH, r(), release(), secrets(), local-stack.sh script

### Community 446 - "internal/gen/api/control.gen #59"
Cohesion: 0.29
Nodes (3): AddIpAllowlistEntry201JSONResponse, AddIpAllowlistEntry403JSONResponse, AddIpAllowlistEntry422JSONResponse

### Community 447 - "internal/gen/api/control.gen #60"
Cohesion: 0.29
Nodes (3): ApproveSenderItem200JSONResponse, ApproveSenderItem401JSONResponse, ApproveSenderItem404JSONResponse

### Community 448 - "internal/gen/api/control.gen #61"
Cohesion: 0.29
Nodes (3): ConfirmVerificationEmail204Response, ConfirmVerificationEmail400JSONResponse, ConfirmVerificationEmail422JSONResponse

### Community 449 - "internal/gen/api/control.gen #62"
Cohesion: 0.29
Nodes (3): CreateRcsAgent201JSONResponse, CreateRcsAgent409JSONResponse, CreateRcsAgent422JSONResponse

### Community 450 - "internal/gen/api/control.gen #63"
Cohesion: 0.29
Nodes (3): CreateScheduledReport201JSONResponse, CreateScheduledReport401JSONResponse, CreateScheduledReport422JSONResponse

### Community 451 - "internal/gen/api/control.gen #64"
Cohesion: 0.29
Nodes (3): CreateSupportTicket201JSONResponse, CreateSupportTicket401JSONResponse, CreateSupportTicket422JSONResponse

### Community 452 - "internal/gen/api/control.gen #65"
Cohesion: 0.29
Nodes (3): DeleteChatbot204Response, DeleteChatbot403JSONResponse, DeleteChatbot404JSONResponse

### Community 453 - "internal/gen/api/control.gen #66"
Cohesion: 0.29
Nodes (3): DeleteContactList204Response, DeleteContactList401JSONResponse, DeleteContactList404JSONResponse

### Community 454 - "internal/gen/api/control.gen #67"
Cohesion: 0.29
Nodes (3): DeleteScheduledReport204Response, DeleteScheduledReport401JSONResponse, DeleteScheduledReport404JSONResponse

### Community 455 - "internal/gen/api/control.gen #68"
Cohesion: 0.29
Nodes (3): DeleteWebhookEndpoint204Response, DeleteWebhookEndpoint403JSONResponse, DeleteWebhookEndpoint404JSONResponse

### Community 456 - "internal/gen/api/control.gen #69"
Cohesion: 0.29
Nodes (3): DismissFlag200JSONResponse, DismissFlag401JSONResponse, DismissFlag404JSONResponse

### Community 457 - "internal/gen/api/control.gen #70"
Cohesion: 0.29
Nodes (3): GetConnection200JSONResponse, GetConnection401JSONResponse, GetConnection404JSONResponse

### Community 458 - "internal/gen/api/control.gen #71"
Cohesion: 0.29
Nodes (3): GetEmailSendingHealth200JSONResponse, GetEmailSendingHealth401JSONResponse, GetEmailSendingHealth404JSONResponse

### Community 459 - "internal/gen/api/control.gen #72"
Cohesion: 0.29
Nodes (3): GetOperatorCampaign200JSONResponse, GetOperatorCampaign401JSONResponse, GetOperatorCampaign404JSONResponse

### Community 460 - "internal/gen/api/control.gen #73"
Cohesion: 0.29
Nodes (3): GetOperatorMessage200JSONResponse, GetOperatorMessage401JSONResponse, GetOperatorMessage404JSONResponse

### Community 461 - "internal/gen/api/control.gen #74"
Cohesion: 0.29
Nodes (3): GetOperatorSupportTicket200JSONResponse, GetOperatorSupportTicket401JSONResponse, GetOperatorSupportTicket404JSONResponse

### Community 462 - "internal/gen/api/control.gen #75"
Cohesion: 0.29
Nodes (3): GetSupportTicket200JSONResponse, GetSupportTicket401JSONResponse, GetSupportTicket404JSONResponse

### Community 463 - "internal/gen/api/control.gen #76"
Cohesion: 0.29
Nodes (3): GetTeamMembers200JSONResponse, GetTeamMembers401JSONResponse, GetTeamMembers403JSONResponse

### Community 464 - "internal/gen/api/control.gen #77"
Cohesion: 0.29
Nodes (3): GetTenants200JSONResponse, GetTenants401JSONResponse, GetTenants422JSONResponse

### Community 465 - "internal/gen/api/control.gen #78"
Cohesion: 0.29
Nodes (3): GetTenantWallet200JSONResponse, GetTenantWallet401JSONResponse, GetTenantWallet404JSONResponse

### Community 466 - "internal/gen/api/control.gen #79"
Cohesion: 0.29
Nodes (3): GetWebhookEndpoint200JSONResponse, GetWebhookEndpoint403JSONResponse, GetWebhookEndpoint404JSONResponse

### Community 467 - "internal/gen/api/control.gen #80"
Cohesion: 0.29
Nodes (3): GetWebhookIntegration200JSONResponse, GetWebhookIntegration403JSONResponse, GetWebhookIntegration404JSONResponse

### Community 468 - "internal/api/description_test (+2 files)"
Cohesion: 0.43
Nodes (6): ptr(), deref(), descriptionOf(), sameString(), TestACampaignKeepsTheDescriptionItWasCreatedWith(), TestAJourneyDescriptionCanBeSetChangedAndCleared()

### Community 469 - "internal/gen/api/control.gen #81"
Cohesion: 0.29
Nodes (3): ListCampaignMessages200JSONResponse, ListCampaignMessages404JSONResponse, ListCampaignMessages422JSONResponse

### Community 470 - "internal/gen/api/control.gen #82"
Cohesion: 0.29
Nodes (3): ListCampaignRecipients200JSONResponse, ListCampaignRecipients404JSONResponse, ListCampaignRecipients422JSONResponse

### Community 471 - "internal/gen/api/control.gen #83"
Cohesion: 0.29
Nodes (3): ListCampaigns200JSONResponse, ListCampaigns401JSONResponse, ListCampaigns422JSONResponse

### Community 472 - "internal/gen/api/control.gen #84"
Cohesion: 0.29
Nodes (3): ListJourneys200JSONResponse, ListJourneys401JSONResponse, ListJourneys422JSONResponse

### Community 473 - "internal/gen/api/control.gen #85"
Cohesion: 0.29
Nodes (3): ListWebhookEndpoints200JSONResponse, ListWebhookEndpoints403JSONResponse, ListWebhookEndpoints422JSONResponse

### Community 474 - "internal/gen/api/control.gen #86"
Cohesion: 0.29
Nodes (3): OperatorConfirmMfa200JSONResponse, OperatorConfirmMfa401JSONResponse, OperatorConfirmMfa409JSONResponse

### Community 475 - "internal/gen/api/control.gen #87"
Cohesion: 0.29
Nodes (3): OperatorDisableMfa204Response, OperatorDisableMfa401JSONResponse, OperatorDisableMfa409JSONResponse

### Community 476 - "internal/gen/api/control.gen #88"
Cohesion: 0.29
Nodes (3): RemoveContactListMember204Response, RemoveContactListMember401JSONResponse, RemoveContactListMember404JSONResponse

### Community 477 - "internal/gen/api/control.gen #89"
Cohesion: 0.29
Nodes (3): RemoveIpAllowlistEntry204Response, RemoveIpAllowlistEntry403JSONResponse, RemoveIpAllowlistEntry404JSONResponse

### Community 478 - "internal/gen/api/control.gen #90"
Cohesion: 0.29
Nodes (3): RequestVoiceCall200JSONResponse, RequestVoiceCall404JSONResponse, RequestVoiceCall501JSONResponse

### Community 479 - "internal/gen/api/control.gen #91"
Cohesion: 0.29
Nodes (3): ResendVerificationEmail204Response, ResendVerificationEmail401JSONResponse, ResendVerificationEmail429JSONResponse

### Community 480 - "internal/gen/api/control.gen #92"
Cohesion: 0.29
Nodes (3): ResendWebhookEvent201JSONResponse, ResendWebhookEvent403JSONResponse, ResendWebhookEvent404JSONResponse

### Community 481 - "internal/gen/api/control.gen #93"
Cohesion: 0.29
Nodes (3): RevokeApiKey204Response, RevokeApiKey403JSONResponse, RevokeApiKey404JSONResponse

### Community 482 - "internal/gen/api/control.gen #94"
Cohesion: 0.29
Nodes (3): RotateApiKey200JSONResponse, RotateApiKey403JSONResponse, RotateApiKey404JSONResponse

### Community 483 - "internal/gen/api/control.gen #95"
Cohesion: 0.29
Nodes (3): SendWebhookTestEvent201JSONResponse, SendWebhookTestEvent403JSONResponse, SendWebhookTestEvent404JSONResponse

### Community 484 - "internal/gen/api/control.gen #96"
Cohesion: 0.29
Nodes (3): TestConnection200JSONResponse, TestConnection401JSONResponse, TestConnection404JSONResponse

### Community 485 - "internal/gen/api/control.gen #97"
Cohesion: 0.29
Nodes (3): UpdateScheduledReport200JSONResponse, UpdateScheduledReport401JSONResponse, UpdateScheduledReport404JSONResponse

### Community 486 - "internal/gen/api/control.gen #98"
Cohesion: 0.29
Nodes (3): ValidateLinkDomain200JSONResponse, ValidateLinkDomain403JSONResponse, ValidateLinkDomain404JSONResponse

### Community 487 - "internal/gen/api/control.gen #99"
Cohesion: 0.29
Nodes (3): VerifyBrandingDomain200JSONResponse, VerifyBrandingDomain403JSONResponse, VerifyBrandingDomain409JSONResponse

### Community 488 - "internal/domain/billing/gateway"
Cohesion: 0.38
Nodes (3): Capture, ManualGateway, Receipt

### Community 489 - "deploy/docker-compose #7"
Cohesion: 0.29
Nodes (6): name, services, volumes, chdata, media, pgdata

### Community 490 - "deploy/docker-compose #8"
Cohesion: 0.29
Nodes (7): depends_on, condition, clickhouse, postgres, redis, condition, condition

### Community 491 - "internal/connector/rcs_template (+2 files)"
Cohesion: 0.29
Nodes (7): adjacentPlaceholders(), consecutivePlaceholders(), contains(), TestAirtelTemplateLimitsAreCheckedBeforeTheTwentyFourHourReview(), TestAirtelVariableSpacingRulesAreEnforced(), ValidateAirtelTemplate(), TestAirtelRefusesACardRatherThanStoringItAsText()

### Community 492 - "internal/gen/api/control.gen (+1 files) #226"
Cohesion: 0.47
Nodes (4): EmailEvent, EmailEventBounceType, EmailEventType, emailEventsOut()

### Community 493 - "db/migrations/00015_verify"
Cohesion: 0.60
Nodes (5): verifications, verifications_rate_limit, verifications_service, verify_services, verify_services_tenant

### Community 494 - "deploy/docker-compose #9"
Cohesion: 0.33
Nodes (6): command, container_name, image, ports, restart, redis

### Community 525 - "db/migrations/00075_chatbots"
Cohesion: 0.70
Nodes (4): chatbot_flows, chatbot_flows_tenant, chatbot_keywords, chatbot_keywords_flow

### Community 526 - "deploy/docker-compose #10"
Cohesion: 0.40
Nodes (5): environment, CLICKHOUSE_DB, CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT, CLICKHOUSE_PASSWORD, CLICKHOUSE_USER

### Community 527 - "internal/domain/compliance/approved_links (+1 files)"
Cohesion: 0.40
Nodes (5): isShortener(), LinkHost(), LinksIn(), TestApprovedLinks(), UnapprovedLink()

### Community 528 - "internal/domain/messaging/receipt_class_test (+2 files)"
Cohesion: 0.40
Nodes (5): containsCode(), TestAReceiptStatDecidesTheErrorClass(), ClassifyCarrierError(), TestCarrierErrorsAreClassifiedAndExplained(), ErrorClass

### Community 529 - "internal/domain/messaging/state_test (+1 files)"
Cohesion: 0.40
Nodes (5): CanTransition(), IsTerminal(), TestIllegalTransitionsAreRefused(), TestLegalTransitions(), TestTerminalStatesAreFinal()

### Community 530 - "scripts/audit-role-access"
Cohesion: 0.70
Nodes (4): probe(), row(), audit-role-access.sh script, tok()

### Community 531 - "scripts/chaos-check"
Cohesion: 0.70
Nodes (4): check(), code(), chaos-check.sh script, signup()

### Community 532 - "internal/api/email (+1 files)"
Cohesion: 0.67
Nodes (3): maskEmail(), FindUnsubscribeToken(), UnsubscribeTarget

### Community 534 - "db/clickhouse/001_messages"
Cohesion: 0.50
Nodes (3): message_events, message_rollup_hourly, messages

### Community 535 - "internal/domain/auth/credentials_test (+1 files)"
Cohesion: 0.50
Nodes (4): NewToken(), TestHashTokenReproducesTheStoredHash(), TestNewTokenIsUnique(), TestNewTokenIsURLSafe()

### Community 536 - "scripts/demo-setup"
Cohesion: 0.83
Nodes (3): ok(), say(), demo-setup.sh script

## Knowledge Gaps
- **2 isolated node(s):** `github.com/saeedafri/sms-be`, `PATH`
  These have ≤1 connection - possible missing edges. (Counts symbols only; 855 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **182 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Server` connect `internal/api/channels (+21 files)` to `internal/api/operator_sends_test (+413 files)`, `internal/store/audience (+63 files)`, `internal/sending/campaign_rcs_test (+60 files)`, `internal/api/testsupport_test (+59 files)`, `internal/sending/coalesce (+38 files)`, `internal/store/messages (+38 files)`, `internal/store/analytics (+48 files)`, `internal/api/links (+22 files)`, `internal/api/developer (+31 files)`, `internal/gen/api/control.gen (+8 files)`, `internal/sending/coalesce (+25 files)`, `internal/domain/billing/postpaid (+6 files)`, `internal/gen/api/control.gen (+20 files)`, `internal/api/operator (+19 files)`, `cmd/operator-admin/rcs_connections (+10 files)`, `internal/api/login_limit (+16 files)`, `internal/gen/api/control.gen (+3 files) #2`, `internal/gen/api/control.gen (+4 files) #1`, `internal/gen/api/control.gen (+3 files) #3`, `internal/connector/email (+5 files)`, `internal/store/hotcache (+10 files)`, `internal/store/verify (+10 files)`, `internal/platform/config/config_test (+6 files)`, `internal/connector/smpp_test (+9 files)`, `internal/gen/api/control.gen (+5 files) #1`, `internal/connector/rcs_webhook_test (+9 files)`, `internal/api/operator_sends (+1 files)`, `internal/gen/api/control.gen (+2 files) #1`, `internal/api/operator_sends (+8 files)`, `internal/gen/api/control.gen (+6 files)`, `internal/gen/api/control.gen (+4 files) #2`, `internal/store/journeys (+5 files)`, `internal/gen/api/control.gen (+2 files) #3`, `internal/api/whatsapp (+6 files)`, `internal/gen/api/control.gen (+4 files) #4`, `internal/store/wallet (+3 files)`, `internal/sending/dnd (+3 files)`, `internal/gen/api/control.gen (+2 files) #5`, `internal/store/server_log (+4 files)`, `internal/gen/api/control.gen (+2 files) #7`, `internal/api/events_campaign_internal_test (+2 files)`, `internal/gen/api/control.gen (+2 files) #8`, `internal/gen/api/control.gen (+2 files) #9`, `internal/gen/api/control.gen (+2 files) #10`, `internal/gen/api/control.gen (+2 files) #11`, `internal/gen/api/control.gen (+2 files) #12`, `internal/gen/api/control.gen (+3 files) #4`, `internal/gen/api/control.gen (+2 files) #13`, `internal/gen/api/control.gen (+2 files) #14`, `internal/api/operator (+2 files) #1`, `internal/gen/api/control.gen (+2 files) #15`, `internal/gen/api/control.gen (+2 files) #16`, `internal/gen/api/control.gen (+2 files) #17`, `internal/gen/api/control.gen (+2 files) #18`, `internal/gen/api/control.gen (+2 files) #19`, `internal/gen/api/control.gen (+2 files) #20`, `internal/api/operator (+2 files) #2`, `internal/gen/api/control.gen (+2 files) #21`, `internal/connector/whatsapp`, `internal/sending/send_journal`, `internal/gen/api/control.gen (+2 files) #22`, `internal/platform/resilience/resilience_test (+2 files)`, `internal/platform/s3put/s3put (+1 files)`, `internal/gen/api/control.gen (+2 files) #23`, `internal/connector/domain_check (+1 files)`, `internal/gen/api/control.gen (+2 files) #24`, `internal/sending/receipt_log`, `internal/gen/api/control.gen (+2 files) #25`, `internal/gen/api/control.gen (+2 files) #26`, `internal/gen/api/control.gen (+2 files) #27`, `internal/gen/api/control.gen (+2 files) #28`, `internal/gen/api/control.gen (+1 files) #111`, `internal/gen/api/control.gen (+1 files) #112`, `internal/gen/api/control.gen (+2 files) #29`, `internal/gen/api/control.gen (+2 files) #30`, `internal/gen/api/control.gen (+2 files) #31`, `internal/api/connection_protocol (+3 files)`, `internal/sending/send_journal_internal_test (+2 files)`, `internal/mailer/mailer (+1 files)`, `internal/sending/campaign (+1 files)`, `internal/api/media (+1 files)`, `internal/api/email (+1 files)`?**
  _High betweenness centrality (0.042) - this node is a cross-community bridge._
- **What connects `github.com/saeedafri/sms-be`, `PATH` to the rest of the system?**
  _2 weakly-connected nodes found - possible missing edges._
- **Should `internal/api/operator_sends_test (+413 files)` be split into smaller, more focused modules?**
  _Cohesion score 0.14062159636289534 - nodes in this community are weakly interconnected._
- **Why does `harness` connect `internal/api/testsupport_test (+59 files)` to `internal/api/operator_sends_test (+413 files)`, `internal/store/audience (+63 files)`, `internal/api/verify_template_match_test (+100 files)`, `internal/api/account_test (+62 files)`, `internal/sending/campaign_rcs_test (+60 files)`, `internal/store/messages (+38 files)`, `internal/store/analytics (+48 files)`, `internal/api/links (+22 files)`, `internal/sending/coalesce (+25 files)`, `internal/api/rcs_carrier_test (+9 files)`, `internal/api/channels (+21 files)`, `cmd/operator-admin/rcs_connections (+10 files)`, `internal/connector/rcs_trustsignal_test (+7 files)`, `internal/domain/audience/content_test (+5 files)`, `internal/api/audience_test (+4 files)`, `internal/api/postpaid_test (+1 files)`, `internal/connector/rcs_vi (+3 files)`, `internal/connector/rcs_jio_test (+3 files)`, `internal/api/team_test (+3 files)`, `internal/api/abuse_guard_test (+2 files)`, `internal/api/route_update_test (+1 files)`, `internal/api/description_test (+2 files)`?**
  _High betweenness centrality (0.030) - this node is a cross-community bridge._
- **Should `internal/store/audience (+63 files)` be split into smaller, more focused modules?**
  _Cohesion score 0.018284421018150414 - nodes in this community are weakly interconnected._
- **Why does `strictHandler` connect `internal/gen/api/control.gen (+1 files) #9` to `internal/gen/api/control.gen (+1 files) #1`, `internal/gen/api/control.gen #1`, `internal/gen/api/control.gen (+8 files)`, `internal/gen/api/control.gen (+1 files) #2`, `internal/gen/api/control.gen (+1 files) #3`, `internal/gen/api/control.gen (+4 files) #1`, `internal/gen/api/control.gen (+2 files) #1`, `internal/gen/api/control.gen (+4 files) #2`, `internal/gen/api/control.gen (+2 files) #3`, `internal/gen/api/control.gen (+1 files) #7`, `internal/gen/api/control.gen (+1 files) #8`, `internal/gen/api/control.gen (+1 files) #10`, `internal/gen/api/control.gen (+2 files) #5`, `internal/gen/api/control.gen (+2 files) #6`, `internal/gen/api/control.gen (+1 files) #12`, `internal/gen/api/control.gen (+1 files) #13`, `internal/gen/api/control.gen (+1 files) #15`, `internal/gen/api/control.gen (+1 files) #16`, `internal/gen/api/control.gen (+1 files) #17`, `internal/gen/api/control.gen (+1 files) #18`, `internal/gen/api/control.gen (+1 files) #19`, `internal/gen/api/control.gen (+1 files) #20`, `internal/gen/api/control.gen (+1 files) #21`, `internal/gen/api/control.gen (+2 files) #7`, `internal/gen/api/control.gen (+1 files) #22`, `internal/gen/api/control.gen (+2 files) #8`, `internal/gen/api/control.gen (+2 files) #9`, `internal/gen/api/control.gen (+2 files) #10`, `internal/gen/api/control.gen (+1 files) #23`, `internal/gen/api/control.gen (+1 files) #24`, `internal/gen/api/control.gen (+1 files) #25`, `internal/gen/api/control.gen (+1 files) #26`, `internal/gen/api/control.gen (+2 files) #11`, `internal/gen/api/control.gen (+1 files) #27`, `internal/gen/api/control.gen (+1 files) #28`, `internal/gen/api/control.gen (+1 files) #29`, `internal/gen/api/control.gen (+1 files) #30`, `internal/gen/api/control.gen (+2 files) #12`, `internal/gen/api/control.gen (+1 files) #31`, `internal/gen/api/control.gen (+1 files) #32`, `internal/gen/api/control.gen (+3 files) #4`, `internal/gen/api/control.gen (+2 files) #13`, `internal/gen/api/control.gen (+1 files) #33`, `internal/gen/api/control.gen (+1 files) #34`, `internal/gen/api/control.gen (+1 files) #35`, `internal/gen/api/control.gen (+1 files) #36`, `internal/gen/api/control.gen (+1 files) #37`, `internal/gen/api/control.gen (+1 files) #38`, `internal/gen/api/control.gen (+1 files) #39`, `internal/gen/api/control.gen (+1 files) #40`, `internal/gen/api/control.gen (+1 files) #41`, `internal/gen/api/control.gen (+1 files) #42`, `internal/gen/api/control.gen (+1 files) #43`, `internal/gen/api/control.gen (+1 files) #44`, `internal/gen/api/control.gen (+1 files) #45`, `internal/gen/api/control.gen (+2 files) #14`, `internal/gen/api/control.gen (+1 files) #46`, `internal/gen/api/control.gen (+1 files) #47`, `internal/gen/api/control.gen (+1 files) #48`, `internal/gen/api/control.gen (+1 files) #49`, `internal/gen/api/control.gen (+1 files) #50`, `internal/gen/api/control.gen (+1 files) #51`, `internal/gen/api/control.gen (+1 files) #52`, `internal/gen/api/control.gen (+1 files) #53`, `internal/gen/api/control.gen (+1 files) #54`, `internal/gen/api/control.gen (+1 files) #55`, `internal/gen/api/control.gen (+1 files) #56`, `internal/gen/api/control.gen (+1 files) #57`, `internal/gen/api/control.gen (+1 files) #58`, `internal/gen/api/control.gen (+1 files) #59`, `internal/gen/api/control.gen (+2 files) #15`, `internal/gen/api/control.gen (+1 files) #60`, `internal/gen/api/control.gen (+1 files) #61`, `internal/gen/api/control.gen (+1 files) #62`, `internal/gen/api/control.gen (+1 files) #63`, `internal/gen/api/control.gen (+1 files) #64`, `internal/gen/api/control.gen (+2 files) #16`, `internal/gen/api/control.gen (+2 files) #17`, `internal/gen/api/control.gen (+2 files) #18`, `internal/gen/api/control.gen (+1 files) #66`, `internal/gen/api/control.gen (+1 files) #67`, `internal/gen/api/control.gen (+1 files) #68`, `internal/gen/api/control.gen (+1 files) #69`, `internal/gen/api/control.gen (+1 files) #70`, `internal/gen/api/control.gen (+1 files) #71`, `internal/gen/api/control.gen (+1 files) #72`, `internal/gen/api/control.gen (+1 files) #73`, `internal/gen/api/control.gen (+1 files) #74`, `internal/gen/api/control.gen (+1 files) #75`, `internal/gen/api/control.gen (+1 files) #76`, `internal/gen/api/control.gen (+1 files) #77`, `internal/gen/api/control.gen (+1 files) #78`, `internal/gen/api/control.gen (+1 files) #79`, `internal/gen/api/control.gen (+1 files) #80`, `internal/gen/api/control.gen (+1 files) #81`, `internal/gen/api/control.gen (+1 files) #82`, `internal/gen/api/control.gen (+1 files) #83`, `internal/gen/api/control.gen (+1 files) #84`, `internal/gen/api/control.gen (+1 files) #85`, `internal/gen/api/control.gen (+1 files) #86`, `internal/gen/api/control.gen (+2 files) #19`, `internal/gen/api/control.gen (+2 files) #20`, `internal/gen/api/control.gen (+1 files) #87`, `internal/gen/api/control.gen (+1 files) #88`, `internal/gen/api/control.gen (+1 files) #89`, `internal/gen/api/control.gen (+1 files) #90`, `internal/gen/api/control.gen (+2 files) #21`, `internal/gen/api/control.gen (+1 files) #91`, `internal/gen/api/control.gen (+1 files) #92`, `internal/gen/api/control.gen (+1 files) #93`, `internal/gen/api/control.gen (+1 files) #94`, `internal/gen/api/control.gen (+1 files) #95`, `internal/gen/api/control.gen (+1 files) #96`, `internal/gen/api/control.gen (+1 files) #97`, `internal/gen/api/control.gen (+1 files) #98`, `internal/gen/api/control.gen (+1 files) #99`, `internal/gen/api/control.gen (+1 files) #100`, `internal/gen/api/control.gen (+2 files) #22`, `internal/gen/api/control.gen (+1 files) #101`, `internal/gen/api/control.gen (+1 files) #102`, `internal/gen/api/control.gen (+1 files) #103`, `internal/gen/api/control.gen (+1 files) #104`, `internal/gen/api/control.gen (+2 files) #23`, `internal/gen/api/control.gen (+2 files) #24`, `internal/gen/api/control.gen (+1 files) #105`, `internal/gen/api/control.gen (+1 files) #106`, `internal/gen/api/control.gen (+1 files) #107`, `internal/gen/api/control.gen (+1 files) #108`, `internal/gen/api/control.gen (+2 files) #25`, `internal/gen/api/control.gen (+2 files) #26`, `internal/gen/api/control.gen (+2 files) #27`, `internal/gen/api/control.gen (+2 files) #28`, `internal/gen/api/control.gen (+1 files) #110`, `internal/gen/api/control.gen (+1 files) #113`, `internal/gen/api/control.gen (+1 files) #114`, `internal/gen/api/control.gen (+1 files) #115`, `internal/gen/api/control.gen (+1 files) #116`, `internal/gen/api/control.gen (+1 files) #117`, `internal/gen/api/control.gen (+1 files) #118`, `internal/gen/api/control.gen (+1 files) #119`, `internal/gen/api/control.gen (+1 files) #120`, `internal/gen/api/control.gen (+1 files) #121`, `internal/gen/api/control.gen (+1 files) #122`, `internal/gen/api/control.gen (+1 files) #123`, `internal/gen/api/control.gen (+1 files) #124`, `internal/gen/api/control.gen (+1 files) #125`, `internal/gen/api/control.gen (+1 files) #126`, `internal/gen/api/control.gen (+1 files) #127`, `internal/gen/api/control.gen (+1 files) #128`, `internal/gen/api/control.gen (+1 files) #129`, `internal/gen/api/control.gen (+1 files) #130`, `internal/gen/api/control.gen (+1 files) #131`, `internal/gen/api/control.gen (+1 files) #132`, `internal/gen/api/control.gen (+2 files) #29`, `internal/gen/api/control.gen (+1 files) #133`, `internal/gen/api/control.gen (+1 files) #134`, `internal/gen/api/control.gen (+1 files) #135`, `internal/gen/api/control.gen (+2 files) #30`, `internal/gen/api/control.gen (+1 files) #136`, `internal/gen/api/control.gen (+1 files) #137`, `internal/gen/api/control.gen (+1 files) #138`, `internal/gen/api/control.gen (+1 files) #139`, `internal/gen/api/control.gen (+1 files) #140`, `internal/gen/api/control.gen (+1 files) #141`, `internal/gen/api/control.gen (+1 files) #142`, `internal/gen/api/control.gen (+1 files) #143`, `internal/gen/api/control.gen (+1 files) #144`, `internal/gen/api/control.gen (+2 files) #31`, `internal/gen/api/control.gen (+1 files) #145`, `internal/gen/api/control.gen (+1 files) #146`, `internal/gen/api/control.gen (+1 files) #147`, `internal/gen/api/control.gen (+1 files) #148`, `internal/gen/api/control.gen (+1 files) #149`, `internal/gen/api/control.gen (+1 files) #150`, `internal/gen/api/control.gen (+1 files) #151`, `internal/gen/api/control.gen (+1 files) #152`, `internal/gen/api/control.gen (+1 files) #153`, `internal/gen/api/control.gen (+1 files) #154`, `internal/gen/api/control.gen (+1 files) #155`, `internal/gen/api/control.gen (+1 files) #156`, `internal/gen/api/control.gen (+1 files) #157`, `internal/gen/api/control.gen (+1 files) #158`, `internal/gen/api/control.gen (+1 files) #159`, `internal/gen/api/control.gen (+1 files) #160`, `internal/gen/api/control.gen (+1 files) #161`, `internal/gen/api/control.gen (+1 files) #162`, `internal/gen/api/control.gen (+1 files) #163`, `internal/gen/api/control.gen (+1 files) #164`, `internal/gen/api/control.gen (+1 files) #165`, `internal/gen/api/control.gen (+1 files) #166`, `internal/gen/api/control.gen (+1 files) #167`, `internal/gen/api/control.gen (+1 files) #168`, `internal/gen/api/control.gen (+1 files) #169`, `internal/gen/api/control.gen (+1 files) #170`, `internal/gen/api/control.gen (+1 files) #171`, `internal/gen/api/control.gen (+1 files) #172`, `internal/gen/api/control.gen (+1 files) #173`, `internal/gen/api/control.gen (+1 files) #174`, `internal/gen/api/control.gen (+1 files) #175`, `internal/gen/api/control.gen (+1 files) #176`, `internal/gen/api/control.gen (+1 files) #177`, `internal/gen/api/control.gen (+1 files) #178`, `internal/gen/api/control.gen (+1 files) #179`, `internal/gen/api/control.gen (+1 files) #180`, `internal/gen/api/control.gen (+1 files) #181`, `internal/gen/api/control.gen (+1 files) #182`, `internal/gen/api/control.gen (+1 files) #183`, `internal/gen/api/control.gen (+1 files) #184`, `internal/gen/api/control.gen (+1 files) #185`, `internal/gen/api/control.gen (+1 files) #186`, `internal/gen/api/control.gen (+1 files) #187`, `internal/gen/api/control.gen (+1 files) #188`, `internal/gen/api/control.gen (+1 files) #189`, `internal/gen/api/control.gen (+1 files) #190`, `internal/gen/api/control.gen (+1 files) #191`, `internal/gen/api/control.gen (+1 files) #192`, `internal/gen/api/control.gen (+1 files) #193`, `internal/gen/api/control.gen (+1 files) #194`, `internal/gen/api/control.gen (+1 files) #195`, `internal/gen/api/control.gen (+1 files) #196`, `internal/gen/api/control.gen (+1 files) #197`, `internal/gen/api/control.gen (+1 files) #198`, `internal/gen/api/control.gen (+1 files) #199`, `internal/gen/api/control.gen (+1 files) #200`, `internal/gen/api/control.gen (+1 files) #201`, `internal/gen/api/control.gen (+1 files) #202`, `internal/gen/api/control.gen (+1 files) #203`, `internal/gen/api/control.gen (+1 files) #204`, `internal/gen/api/control.gen (+1 files) #205`, `internal/gen/api/control.gen (+1 files) #206`, `internal/gen/api/control.gen (+1 files) #207`, `internal/gen/api/control.gen (+1 files) #208`, `internal/gen/api/control.gen (+1 files) #209`, `internal/gen/api/control.gen (+1 files) #210`, `internal/gen/api/control.gen (+1 files) #211`, `internal/gen/api/control.gen (+1 files) #212`, `internal/gen/api/control.gen (+1 files) #213`, `internal/gen/api/control.gen (+1 files) #214`, `internal/gen/api/control.gen (+1 files) #215`, `internal/gen/api/control.gen (+1 files) #216`, `internal/gen/api/control.gen (+1 files) #217`, `internal/gen/api/control.gen (+1 files) #218`, `internal/gen/api/control.gen (+1 files) #219`, `internal/gen/api/control.gen (+1 files) #220`, `internal/gen/api/control.gen (+1 files) #221`, `internal/gen/api/control.gen (+1 files) #222`, `internal/gen/api/control.gen (+1 files) #223`, `internal/gen/api/control.gen (+1 files) #224`, `internal/gen/api/control.gen (+1 files) #225`?**
  _High betweenness centrality (0.016) - this node is a cross-community bridge._
- **Should `internal/api/verify_template_match_test (+100 files)` be split into smaller, more focused modules?**
  _Cohesion score 0.012633886506547698 - nodes in this community are weakly interconnected._