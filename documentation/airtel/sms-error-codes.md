# Airtel SMS error codes: what each one means in Relay

Generated on 19 Dec 2026 from `db/migrations/00094_airtel_failure_codes.sql`
and checked against `source/Airtel SMS Error Code Sheet Updated.xlsx` (tabs
SKV, DLT, DLT_CTA, ABMS_Submit_Err).

**Result: all 129 codes in the sheet are handled.** 128 have an Airtel rule
(135 rules in all, because codes the sheet says arrive "in neither" get both a
submit and a receipt rule). The one left, SKV `88` (ESME_RTHROTTLED in
submit_sm_resp), is caught by the generic rule `0x00000058` →
`route_throttled`, which slows down and retries on its own.

## How an Airtel code is read

- **In `submit_sm_resp`** the code is matched as the hex command_status Relay
  stores: Airtel's `9014` is `0x00002336`.
- **In a receipt** the code is matched on the `err:` value alone, so
  `REJECTD:611` and `REJECTED:0611` both find `611`. A generic `REJECTED`
  prefix rule exists because Airtel uses that spelling too.
- Rules apply only to a connection whose carrier is named `AIRTEL`.
- Sheet quirk: DLT `627` "Suspended by PE" arrives with err `640`, which is
  why both are mapped to the same answer.
- Tests: `internal/api/airtel_failures_test.go` (database) and
  `internal/connector/rcs_airtel_errors_test.go`.

## Full table

| Code | Arrives as | Sheet tab | What Airtel says | Relay code | Layer | Retry |
|---|---|---|---|---|---|---|
| 1 | receipt err `1` | ABMS_Submit_Err | Message too long | `message_format_rejected` | ours | no |
| 2 | receipt err `2` | ABMS_Submit_Err | Command length is invalid | `platform_request_invalid` | ours | no |
| 3 | receipt err `3` | ABMS_Submit_Err | Command ID is invalid or not supported | `platform_request_invalid` | ours | no |
| 4 | receipt err `4` | ABMS_Submit_Err | Incorrect bind status for given command | `platform_request_invalid` | ours | no |
| 5 | receipt err `5` | ABMS_Submit_Err | Already bound | `platform_request_invalid` | ours | no |
| 6 | receipt err `6` | ABMS_Submit_Err | Invalid Priority Flag | `platform_request_invalid` | ours | no |
| 7 | receipt err `7` | ABMS_Submit_Err | Invalid registered delivery flag | `platform_request_invalid` | ours | no |
| 8 | receipt err `8` | ABMS_Submit_Err | System error | `carrier_system_error` | carrier | yes |
| 9 | receipt err `9` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 10 | receipt err `10` | ABMS_Submit_Err | Invalid source address | `sender_invalid_for_route` | sender_setup | no |
| 11 | receipt err `11` | ABMS_Submit_Err | Invalid destination address | `recipient_number_invalid` | handset | no |
| 12 | receipt err `12` | ABMS_Submit_Err | Message ID is invalid | `platform_request_invalid` | ours | no |
| 13 | receipt err `13` | ABMS_Submit_Err | Bind failed | `carrier_unauthorized` | ours | no |
| 14 | receipt err `14` | ABMS_Submit_Err | Invalid password | `carrier_unauthorized` | ours | no |
| 15 | receipt err `15` | ABMS_Submit_Err | Invalid System ID | `carrier_unauthorized` | ours | no |
| 16 | receipt err `16` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 17 | receipt err `17` | ABMS_Submit_Err | Canceling message failed | `platform_request_invalid` | ours | no |
| 18 | receipt err `18` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 19 | receipt err `19` | ABMS_Submit_Err | Message replacement failed | `platform_request_invalid` | ours | no |
| 20 | receipt err `20` | ABMS_Submit_Err | Message queue full | `carrier_queue_full` | carrier | yes |
| 21 | receipt err `21` | ABMS_Submit_Err | Invalid service type | `platform_request_invalid` | ours | no |
| 51 | receipt err `51` | ABMS_Submit_Err | Invalid number of destinations | `platform_request_invalid` | ours | no |
| 52 | receipt err `52` | ABMS_Submit_Err | Invalid distribution list name | `platform_request_invalid` | ours | no |
| 64 | receipt err `64` | ABMS_Submit_Err | Invalid destination flag | `platform_request_invalid` | ours | no |
| 65 | receipt err `65` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 66 | receipt err `66` | ABMS_Submit_Err | Invalid submit with replace request | `platform_request_invalid` | ours | no |
| 67 | receipt err `67` | ABMS_Submit_Err | Invalid esm class set | `platform_request_invalid` | ours | no |
| 68 | receipt err `68` | ABMS_Submit_Err | Invalid submit to distribution list | `platform_request_invalid` | ours | no |
| 69 | receipt err `69` | ABMS_Submit_Err | Submitting message has failed | `carrier_submit_failed` | carrier | yes |
| 70 | receipt err `70` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 71 | receipt err `71` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 72 | receipt err `72` | ABMS_Submit_Err | Invalid source address type of number ( TON ) | `address_format_invalid` | ours | no |
| 73 | receipt err `73` | ABMS_Submit_Err | Invalid source address numbering plan ( NPI ) | `address_format_invalid` | ours | no |
| 80 | receipt err `80` | ABMS_Submit_Err | Invalid destination address type of number ( TON ) | `address_format_invalid` | ours | no |
| 81 | receipt err `81` | ABMS_Submit_Err | Invalid destination address numbering plan ( NPI ) | `address_format_invalid` | ours | no |
| 82 | receipt err `82` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 83 | receipt err `83` | ABMS_Submit_Err | Invalid system type | `platform_request_invalid` | ours | no |
| 84 | receipt err `84` | ABMS_Submit_Err | Invalid replace_if_present flag | `platform_request_invalid` | ours | no |
| 85 | receipt err `85` | ABMS_Submit_Err | Invalid number of messages | `platform_request_invalid` | ours | no |
| 86 | receipt err `86` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 87 | receipt err `87` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 88 | receipt err `88` | ABMS_Submit_Err, SKV | ESME_RTHROTTLED — SKV_THROTTLE_ERROR | `route_throttled` | ours | yes |
| 89 | receipt err `89` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 96 | receipt err `96` | ABMS_Submit_Err | Reserved | `carrier_rejected` | carrier | no |
| 97 | receipt err `97` | ABMS_Submit_Err | Invalid scheduled delivery time | `platform_request_invalid` | ours | no |
| 98 | receipt err `98` | ABMS_Submit_Err | Invalid Validity Period value | `validity_invalid` | ours | no |
| 99 | receipt err `99` | ABMS_Submit_Err | Predefined message not found | `platform_request_invalid` | ours | no |
| 100 | receipt err `100` | ABMS_Submit_Err | ESME Receiver temporary error | `receiver_temporary_error` | carrier | yes |
| 101 | receipt err `101` | ABMS_Submit_Err | ESME Receiver permanent error | `receiver_permanent_error` | carrier | no |
| 102 | receipt err `102` | ABMS_Submit_Err | ESME Receiver reject message error | `receiver_rejected` | carrier | no |
| 103 | receipt err `103` | ABMS_Submit_Err | Message query request failed | `platform_request_invalid` | ours | no |
| 192 | receipt err `192` | ABMS_Submit_Err | Error in the optional part of the PDU body | `platform_request_invalid` | ours | no |
| 193 | receipt err `193` | ABMS_Submit_Err | TLV not allowed | `platform_request_invalid` | ours | no |
| 194 | receipt err `194` | ABMS_Submit_Err | Invalid parameter length | `platform_request_invalid` | ours | no |
| 195 | receipt err `195` | ABMS_Submit_Err | Expected TLV missing | `platform_request_invalid` | ours | no |
| 196 | receipt err `196` | ABMS_Submit_Err | Invalid TLV value | `platform_request_invalid` | ours | no |
| 200 | receipt err `200` | DLT | Scrub Success and DND Failed | `dnd_blocked` | regulator | no |
| 254 | receipt err `254` | ABMS_Submit_Err | Transaction delivery failure | `carrier_undelivered` | carrier | no |
| 255 | receipt err `255` | ABMS_Submit_Err | Unknown error | `carrier_rejected` | carrier | no |
| 256 | receipt err `256` | ABMS_Submit_Err | ESME not authorised to use specified servicetype | `platform_request_invalid` | ours | no |
| 257 | receipt err `257` | ABMS_Submit_Err | ESME prohibited from using specified operation | `platform_request_invalid` | ours | no |
| 258 | receipt err `258` | ABMS_Submit_Err | Specified servicetype is unavailable | `platform_request_invalid` | ours | no |
| 259 | receipt err `259` | ABMS_Submit_Err | Specified servicetype is denied | `platform_request_invalid` | ours | no |
| 260 | receipt err `260` | ABMS_Submit_Err | Invalid data coding scheme | `message_format_rejected` | ours | no |
| 261 | receipt err `261` | ABMS_Submit_Err | Invalid source address subunit | `platform_request_invalid` | ours | no |
| 262 | receipt err `262` | ABMS_Submit_Err | Invalid destination address subunit | `platform_request_invalid` | ours | no |
| 508 | receipt err `508` | SKV | ESME_RSYSERR — Connection timeout from DLT | `carrier_system_error` | carrier | yes |
| 509 | receipt err `509` | SKV | ESME_RSYSERR_ABMS — Connection timeout from ABMS | `carrier_system_error` | carrier | yes |
| 527 | receipt err `527` | SKV | ESME_MULTI_MISSING_PART — ESME_MULTI_MISSING_PART is missing | `carrier_system_error` | carrier | yes |
| 532 | receipt err `532` | SKV | MP_VECTORIZATION_ERROR — Multipart Vectorisation Error | `carrier_system_error` | carrier | yes |
| 533 | receipt err `533` | SKV | MP_NORMALIZATION_ERROR — Multipart Normalisation Error | `carrier_system_error` | carrier | yes |
| 534 | receipt err `534` | SKV | GENERATE_SCRUB_ZERO_ERROR — Component Scrub Zero Error | `carrier_system_error` | carrier | yes |
| 600 | receipt err `600` | DLT | Scrubbing Not Happened at DLT | `carrier_system_error` | carrier | yes |
| 611 | receipt err `611` | DLT | Invalid entity id provided/Invalid Header id for this Entity | `dlt_entity_invalid` | sender_setup | no |
| 612 | receipt err `612` | DLT | Invalid CLI | `dlt_header_invalid` | sender_setup | no |
| 613 | receipt err `613` | DLT | Invalid Template id | `dlt_template_not_registered` | sender_setup | no |
| 614 | receipt err `614` | DLT | The template does not match with CLI | `sender_template_mismatch` | sender_setup | no |
| 615 | receipt err `615` | DLT | Template or header Invalid | `dlt_template_inactive` | sender_setup | no |
| 616 | receipt err `616` | DLT | Invalid category provided | `dlt_category_mismatch` | sender_setup | no |
| 625 | receipt err `625` | DLT | Permanent Suspended due to non-Usage | `dlt_header_invalid` | sender_setup | no |
| 626 | receipt err `626` | DLT | Temporary Header suspended due to validity | `dlt_header_invalid` | sender_setup | no |
| 627 | receipt err `627` | DLT | Suspended by PE | `dlt_header_invalid` | sender_setup | no |
| 635 | receipt err `635` | DLT | Template variable exceed max legnth | `dlt_variable_too_long` | sender_setup | no |
| 638 | receipt err `638` | DLT | Template usage | `dlt_template_inactive` | sender_setup | no |
| 639 | receipt err `639` | DLT | Template Un-verified | `dlt_template_inactive` | sender_setup | no |
| 640 | receipt err `640` | DLT | Suspended by Customer | `dlt_header_invalid` | sender_setup | no |
| 641 | receipt err `641` | DLT | (Permanent Header suspended due to un-verified by PE | `dlt_header_invalid` | sender_setup | no |
| 650 | receipt err `650` | DLT | DND preference Set | `dnd_blocked` | regulator | no |
| 666 | receipt err `666` | DLT | SMS Content mismatch | `template_body_mismatch` | sender_setup | no |
| 677 | receipt err `677` | DLT | Invalid Telemarketer ID | `dlt_telemarketer_invalid` | ours | no |
| 678 | receipt err `678` | DLT | Telemarketer ID does not exist/Inactive | `dlt_telemarketer_invalid` | ours | no |
| 679 | receipt err `679` | DLT | Recharge Insufficient ( for Prepaid) | `carrier_account_unfunded` | ours | no |
| 680 | receipt err `680` | DLT | Telemarketer ID blacklisted | `dlt_telemarketer_invalid` | ours | no |
| 683 | receipt err `683` | DLT | SMS Type of header does not match Template | `dlt_category_mismatch` | sender_setup | no |
| 687 | receipt err `687` | DLT | SMS Type is not matched with header/Template SMS Type | `dlt_category_mismatch` | sender_setup | no |
| 690 | receipt err `690` | DLT | Suspect inappropriate Content | `content_blocked` | sender_setup | no |
| 700 | receipt err `700` | DLT_CTA | No CTA whitelisted | `url_not_whitelisted` | regulator | no |
| 701 | receipt err `701` | DLT_CTA | URL CTA not matched with whitelisted data | `url_not_whitelisted` | regulator | no |
| 702 | receipt err `702` | DLT_CTA | Email CTA not matched with whitelisted data | `url_not_whitelisted` | regulator | no |
| 703 | receipt err `703` | DLT_CTA | phone number not matched with whitelisted data | `url_not_whitelisted` | regulator | no |
| 801 | receipt err `801` | DLT | Entity is blacklisted | `dlt_entity_invalid` | sender_setup | no |
| 802 | receipt err `802` | DLT | EntityID Inactive/Not registered with Airtel | `dlt_entity_invalid` | sender_setup | no |
| 803 | receipt err `803` | DLT | Header is blacklisted | `dlt_header_invalid` | sender_setup | no |
| 804 | receipt err `804` | DLT | Header Inactive/Not registered with Airtel | `dlt_header_invalid` | sender_setup | no |
| 805 | receipt err `805` | DLT | Template_id Inactive/Blacklisted with Airtel | `dlt_template_inactive` | sender_setup | no |
| 811 | receipt err `811` | DLT | PE-TM chain is inactive. | `dlt_chain_invalid` | sender_setup | no |
| 812 | receipt err `812` | DLT | Invalid PE-TM hash. | `dlt_chain_invalid` | sender_setup | no |
| 813 | receipt err `813` | DLT | Hash does not match with PE-TM Chain. | `dlt_chain_invalid` | sender_setup | no |
| 9003 | submit_sm_resp `0x0000232B` | SKV | ESME_RINVCMDID — Invalid command ID - like Query_sm or data_sm | `platform_request_invalid` | ours | no |
| 9010 | submit_sm_resp `0x00002332` | SKV | ESME_RINVSRCADR — Invalid CLI (If CLI is blank) | `platform_request_invalid` | ours | no |
| 9011 | submit_sm_resp `0x00002333` | SKV | ESME_RINVDSTADR — Invalid RTN (10 digit check and Blank) - Currently disabled in production | `recipient_number_invalid` | handset | no |
| 9014 | receipt err `9014` | SKV | ESME_RINVPASWD — Invalid TM Password | `carrier_unauthorized` | ours | no |
| 9014 | submit_sm_resp `0x00002336` | SKV | ESME_RINVPASWD — Invalid TM Password | `carrier_unauthorized` | ours | no |
| 9015 | receipt err `9015` | SKV | ESME_RINVSYSID — Invalid TM Username | `carrier_unauthorized` | ours | no |
| 9015 | submit_sm_resp `0x00002337` | SKV | ESME_RINVSYSID — Invalid TM Username | `carrier_unauthorized` | ours | no |
| 9016 | receipt err `9016` | SKV | JMS_QUEUE_ERROR_CODE — Error from JMS queue | `carrier_system_error` | carrier | yes |
| 9016 | submit_sm_resp `0x00002338` | SKV | JMS_QUEUE_ERROR_CODE — Error from JMS queue | `carrier_system_error` | carrier | yes |
| 9018 | submit_sm_resp `0x0000233A` | SKV | GOV_HEADER_ERROR_CODE — CLI is not present in GOV header lookup | `dlt_header_invalid` | sender_setup | no |
| 9019 | submit_sm_resp `0x0000233B` | SKV | GOV_HEADER_INVALID_ACCOUNT_TYPE_ERROR_CODE — GOV Header - Invalid account type | `dlt_header_invalid` | sender_setup | no |
| 9020 | receipt err `9020` | SKV | MSG_QUEUE_FULL — Message Queue Full | `carrier_queue_full` | carrier | yes |
| 9020 | submit_sm_resp `0x0000233C` | SKV | MSG_QUEUE_FULL — Message Queue Full | `carrier_queue_full` | carrier | yes |
| 9021 | submit_sm_resp `0x0000233D` | SKV | ESME_RINVSERTYP — Invalid service type (In case TM uses Transactional account on a promotional port or vice versa) | `platform_request_invalid` | ours | no |
| 9022 | submit_sm_resp `0x0000233E` | SKV | MSG_IN_SHORT_MSG_AND_PAYLOAD — Message should not be present in both short_msg and msg_payload | `platform_request_invalid` | ours | no |
| 9024 | submit_sm_resp `0x00002340` | SKV | TAG_TM_ID_ABSENT — The required tag of TM id is missing | `dlt_telemarketer_invalid` | ours | no |
| 9025 | submit_sm_resp `0x00002341` | SKV | TAG_TEMPLATE_ID_ABSENT — The required tag of Template id is missing | `dlt_ids_missing` | regulator | no |
| 9026 | submit_sm_resp `0x00002342` | SKV | TAG_PE_ID_ABSENT — The required tag of PE id is missing | `dlt_ids_missing` | regulator | no |
| 9028 | receipt err `9028` | SKV | ESME_RELAY_NB_JMS_ERROR — Relay NB JMS error | `carrier_system_error` | carrier | yes |
| 9028 | submit_sm_resp `0x00002344` | SKV | ESME_RELAY_NB_JMS_ERROR — Relay NB JMS error | `carrier_system_error` | carrier | yes |
| 9029 | receipt err `9029` | SKV | ESME_DLR_RETRY_JMS_ERROR — DLR retry JMS error | `carrier_system_error` | carrier | yes |
| 9029 | submit_sm_resp `0x00002345` | SKV | ESME_DLR_RETRY_JMS_ERROR — DLR retry JMS error | `carrier_system_error` | carrier | yes |
| 9030 | submit_sm_resp `0x00002346` | SKV | ESME_INVD_TM_EXN_ID — TM_ID is invalid or external id is blank | `dlt_telemarketer_invalid` | ours | no |
| 9031 | receipt err `9031` | SKV | RETRY_REACHED_MAX_LIMIT — Retry profile max limit reached | `carrier_system_error` | carrier | yes |
| 9031 | submit_sm_resp `0x00002347` | SKV | RETRY_REACHED_MAX_LIMIT — Retry profile max limit reached | `carrier_system_error` | carrier | yes |
| 9067 | submit_sm_resp `0x0000236B` | SKV | ESME_RINVDESMCLASS — Invalid ESM Class (0 single, 64 for multi) | `platform_request_invalid` | ours | no |
| 9069 | submit_sm_resp `0x0000236D` | SKV | SUBMIT_SM_FAILED — Invalid data coding(Support only 0,3,8) | `message_format_rejected` | ours | no |
