# VIDEOCON error codes: what each one means in Relay

Generated on 19 Dec 2026 from `db/migrations/00091_videocon_failure_codes.sql`
and checked line by line against the four sheets in `source/`.

**Result: all 173 codes in the sheets have a rule.** None are missing and
none are extra. The only codes without a rule are the ones that should not
have one:

- `0` in S_errors means "delivered". It is a success, not a failure.
- The "reserved" ranges in T_Excel (606–609, 613–619, 624–629, 638–649,
  653–659, 661–669) are unused. If one ever arrives, it gets the generic
  receipt answer (UNDELIV, REJECTD and so on).

## How a VIDEOCON receipt is read

- The rule matches the `err:` value of the delivery receipt alone, under any
  `stat`, with or without leading zeros: `5307` answers `UNDELIV:5307` and
  `REJECTD:05307`.
- The rules apply only to a connection whose carrier is named `VIDEOCON` (case
  does not matter). An SMPP connection named anything else, for example `VIDEOCON_TX`,
  gets **none** of them.
- The same `err` from another carrier keeps its own answer. JIO `5307` stays
  the generic "operator could not deliver".
- Tests: `internal/api/videocon_failures_test.go` (needs the database, so it
  runs under `make test` on the server).

## Two mappings that are judgement calls

| Err | Sheet says | Relay says | Why it is debatable |
|---|---|---|---|
| 5206 | Alphabetic request on Promo port | `dlt_header_invalid` | It is really "alphabetic header sent on a promotional route". `sender_invalid_for_route` would be more exact. |
| 5310 | Content multipart not complete | `carrier_network_error` (retry) | A missing part of a long message. It may be ours (concatenation), not the network's. |

Neither is wrong. Change them only if real traffic shows otherwise.

## What the sheets do not cover

- **Submit refusals (`submit_sm_resp`).** All four sheets list receipt codes.
  The capture `docs/videocon-submit-0x809.pcap` shows VIDEOCON answering a
  submit with command_status `0x809` (2057). No rule exists for it, so the
  customer sees "We could not work out why this message failed". **Ask
  VIDEOCON for their submit_sm_resp code list.** It looks like the same
  family as the HTTP API's status codes (2051 sender not found, 2054 invalid
  number, 2070 auth failure).
- **`source/API_Document.docx`** describes an HTTP send API (`/fe/api/v1/send`,
  `multiSend`, JSON, XML). Relay does not use it: it sends over SMPP. It is
  kept here for reference. Confirm with the sender that it is VIDEOCON's.

## Full table

| Err | What VIDEOCON says | Sheet | Relay code | Layer | Retry | Customer sees |
|---|---|---|---|---|---|---|
| 1 | Source not found/EC_UNKNOWN_SUBSCRIBER / The number does not exist or it has not been assigned to any active subscriber in the operator’s us | Delivery list, S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 2 | Sink not found/EC_UNKNOWN_BASE_STATION | S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 5 | Location not found/EC_UNIDENTIFIED_SUBSCRIBER | S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 6 | Location blocked/Absent subscriber / The subscriber is detected unavailable as there was no paging response from the handset. This is often  | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 8 | Message not submit/FSM TIMEOUT / Message expired within the operator and failure reason can be network failure. | Delivery list | `delivery_expired` | carrier | yes | The operator could not deliver within the validity period. The handset was most likely off or out of coverage |
| 9 | Unsupported number plan/EC_ILLEGAL_SUBSCRIBER / Number is invalid or network routing issue. Rejection due to failed authentication or filter | Delivery list | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 11 | Message not DELIVER or STATUS/EC_TELESERVICE_NOT_PROVISIONED / The subscriber’s mobile service has been suspended by the operator. | Delivery list, S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 12 | Dialling zone not found/EC_ILLEGAL_EQUIPMENT / Illegal Equipment - Rejection due to subscription, handset or network not supporting SMS. | Delivery list, S_errors | `handset_sms_unsupported` | handset | no | This phone or its plan cannot receive SMS |
| 13 | Not home zone and IMSI not allowed/EC_CALL_BARRED / Message is rejected due to barring of message service; blocking is set by operator or su | Delivery list, S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 15 | Screening block/CUG REJECT | S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 20 | Originating reservation failed/EC_SS_INCOMPATIBILITY / SS Incompatibility - Temporary network error - will be retried | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 21 | Originating reservation denied subscription not found/EC_FACILITY_NOT_SUPPORTED / Facility Not Supported | Delivery list, S_errors | `handset_sms_unsupported` | handset | no | This phone or its plan cannot receive SMS |
| 27 | Absent subscriber / Number switch off or not registered in network | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 31 | Terminating reservation denied subscription not found/EC_SUBSCRIBER_BUSY_FOR_MT_SMS | S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 32 | Terminating reservation denied subscription state illegal/EC_SM_DELIVERY_FAILURE / SM Delivery Failure | Delivery list, S_errors | `carrier_undelivered` | carrier | no | The operator reported it could not deliver |
| 33 | Terminating reservation denied call case blocked for subscription/EC_MESSAGE_WAITING_LIST_FULL / Message Waiting List Full - Handset memory  | Delivery list | `handset_memory_full` | handset | yes | The phone's message inbox is full |
| 34 | Terminating reservation denied call case blocked for subscription type/EC_SYSTEM_FAILURE / System Failure - System may be not available at t | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 35 | System is congested/VMSC:data lacked | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 40 | System is congested | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 41 | Originating IMSI mismatch/VMSC:unexpected data | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 54 | Retry scheme ended / DLR not received on time | S_errors | `delivery_expired` | carrier | yes | The operator could not deliver within the validity period. The handset was most likely off or out of coverage |
| 60 | Originator blocked | S_errors | `sender_blocked` | sender_setup | no | The operator blocked this sender ID |
| 61 | Destination blocked | S_errors | `recipient_blocked_by_operator` | carrier | no | The operator blocks messages to this number |
| 62 | Keyword blocked/Absent subscriber | S_errors | `content_blocked` | sender_setup | no | The operator's filter blocked the content of this message |
| 64 | Blocked due to exceeded quota | S_errors | `carrier_quota_exceeded` | ours | yes | Our account with the operator reached its sending quota |
| 65 | Loop detected/Absent subscriber | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 66 | Data coding scheme blocked | S_errors | `message_format_rejected` | ours | no | The operator does not accept this message's character set or format |
| 67 | Information element identifier blocked | S_errors | `message_format_rejected` | ours | no | The operator does not accept this message's character set or format |
| 69 | Destination Flooding/ more then 300 requests on single number in 30 Minutes | S_errors | `recipient_flooding` | carrier | yes | Too many messages went to this number in a short time |
| 81 | Location mismatch between provided location and location known to HLR./Service not supported / Operator Network wrong configuration error | Delivery list | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 87 | ESME router/Provider Error (In case of any failures observed in TCAP level this error will generate). / Routing Error | Delivery list | `carrier_route_unavailable` | carrier | yes | The operator had no working route to this number |
| 88 | Network fluctuation from far End Operator(Temporary Error) / Fluctuation in network signaling links with different nodes | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 91 | PROVIDER-ABORT | Delivery list | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 93 | Equipment protocol error / General network protocol error caused by incompatible operator network protocol versions or parameters between tw | Delivery list | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 98 | Subscriber does not belong to the expected service category | S_errors | `handset_sms_unsupported` | handset | no | This phone or its plan cannot receive SMS |
| 99 | Invalid Short Message Entity address | S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 101 | Facility not supported/Visitor Mobile Switching Center : the called MS poweroff | S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 103 | Unexpected data value/ROUTE NOT ACTIVE | S_errors | `carrier_route_unavailable` | carrier | yes | The operator had no working route to this number |
| 104 | Data missing/OFF-NET NOT ACTIVE FOR ACCOUNT/ ON-NET ROUTES NOT DEFINED | S_errors | `carrier_route_unavailable` | carrier | yes | The operator had no working route to this number |
| 106 | UNKNOWN service centre address | S_errors | `carrier_route_unavailable` | carrier | yes | The operator had no working route to this number |
| 108 | Invalid short message entity address | S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 109 | Subscriber not service centre subscriber/MSISDN SERIES NOT CONFIGURED / The number does not exist or it has not been assigned to any active  | Delivery list, S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 110 | Reject/NOT ABLE TO GET FINAL ROUTE | S_errors | `carrier_route_unavailable` | carrier | yes | The operator had no working route to this number |
| 113 | Network  Exception | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 126 | EC_OR_invalidOriginatingReference | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 127 | EC_OR_encapsulatedAC_NotSupported | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 128 | EC_OR_transportProtectionNotAdequate | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 134 | Map Dialog Rejected Refuse Reason: Remote Node not reachable | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 135 | Map Dialog Rejected Provider Reason: Provider malfunction | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 136 | Map Dialog Rejected Provider Reason: Transaction Released | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 139 | Map Dialog Rejected Provider Reason: Version Incompatibility | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 143 | Map Dialog User Abort Diagnostic Info: Handover cancellation | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 150 | UNKNOWN subscriber/Map Dialog User Abort User Reason: User specific reason / The number does not exist or it has not been assigned to any ac | Delivery list, S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 151 | Call barred/Map Dialog User Abort User Reason: User resource limitation / SMS services not configured or Recharge not done | Delivery list, S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 152 | Teleservice not provisioned/EC_NNR_noTranslationForAnAddressOfSuchNature / The subscriber’s mobile service has been suspended by the operato | Delivery list, S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 153 | Absent subscriber/EC_NNR_noTranslationForThisSpecificAddress / Network routing error | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 154 | Facility not supported/EC_NNR_subsystemCongestion / SMS services not configured or Recharge not done | Delivery list, S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 155 | System failure/EC_NNR_subsystemFailure | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 157 | Data missing/EC_NNR_MTPfailure | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 160 | Reject/EC_NNR_errorInMessageTransportXUDT | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 161 | Local cancel/EC_NNR_errorInLocalProcessingXUDT | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 162 | Abort/EC_NNR_destinationCannotPerformReassemblyXUDT | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 180 | MAP-Open Refuse reason: Node Not Reached | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 189 | MAP-U-Abort User Reason: User Specific Reason | S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 200 | Unidentified subscriber/OPERATOR BLOCKED FOR ACCOUNT | Delivery list, S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 201 | Absent subscriber IMSI detached/EC_unknown Subscriber / Subscriber not present in network from last 72 Hours | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 202 | Absent subscriber no page response/Unknown Base Station / The subscriber is offline in the network, as confirmed by the handset’s paging res | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 203 | Subscriber busy for MT-SMS/Unknown MSC / Subscriber Busy For MT receiving SMS. Amy happen when two SIMs in one mobile & busy with call. | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 204 | Facility not supported (Blocked senderid/content from far end operator) | S_errors | `sender_or_content_blocked` | sender_setup | no | The receiving operator blocked this sender or its content |
| 205 | Illegal subscriber/EC_Unidentified Subscriber / The number does not exist or it has not been assigned to any active subscriber in the operat | Delivery list, S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 206 | Illegal equipment/Absent Subscriber for SM / The operator/carrier is temporarily unable to reach the end user’s device. | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 207 | System failure/Unknown Equipment / The operator/carrier is temporarily unable to reach the end user’s device. | Delivery list, S_errors | `handset_unreachable` | handset | yes | The phone was switched off, busy or out of coverage |
| 208 | Unexpected data value/Roaming Not Allowed / Roaming facility barred for subscriber | Delivery list, S_errors | `recipient_barred` | handset | no | This number cannot receive messages: its service is barred, suspended or not recharged |
| 209 | Data missing/Illegal Subscriber | S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 210 | Memory capacity exceeded/Illegal SS Operation / Handset Memory - There has been a mobile subscriber equipment error whereas the handset memo | Delivery list, S_errors | `handset_memory_full` | handset | yes | The phone's message inbox is full |
| 211 | Equipment protocol error/SS Error Status / There has been a mobile subscriber equipment error. | Delivery list, S_errors | `handset_error` | handset | yes | The phone reported an error while receiving the message |
| 212 | Equipment not short message equipped/SS Not Available | S_errors | `handset_sms_unsupported` | handset | no | This phone or its plan cannot receive SMS |
| 213 | Reject/SS Subscription Violation / There has been a mobile subscriber equipment error. | Delivery list, S_errors | `handset_error` | handset | yes | The phone reported an error while receiving the message |
| 214 | Local cancel/SS Incompatible | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 215 | Abort/HLR:limited due to MS roaming' | Delivery list, S_errors | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 216 | Exception/Internal IPC memory allocation Failure | S_errors | `carrier_system_error` | carrier | yes | The operator had a system error |
| 217 | UNKNOWN/Internal IPC Router Failure | Delivery list, S_errors | `recipient_number_invalid` | handset | no | This number does not exist or is not in service |
| 412 | EC_NotSubmittedToSmppChannel / Inbound SM can not be transferred via SMPP due to the lack of SMPP connectivity. | Delivery list | `carrier_system_error` | carrier | yes | The operator had a system error |
| 511 | SPAM_Fail | Delivery list, S_errors | `content_blocked` | sender_setup | no | The operator's filter blocked the content of this message |
| 600 | ENTITY_NOT_FOUND / No record found with EID as primary key | T_Excel | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 601 | ENTITY_NOT_REGISTERED / No entry of entity on the platform. | T_Excel | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 602 | ENTITY_INACTIVE / Entity is inactive on the platform, ex: {QL:I} | T_Excel | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 603 | ENTITY_BLACKLISTED / Entity is blacklisted on all platforms | T_Excel | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 604 | INVALID_ENTITY_ID / Received wrong entity id format or no entity id tag. | T_Excel | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 605 | ENTITY_ID_NOT_ALLOWE D_FOR_TM / Principal entity is not allowed for the TM | T_Excel | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 610 | TELEMARKETER_NOT_RE GISTERED / No entry of TMID on the platform. | T_Excel | `dlt_telemarketer_invalid` | ours | no | DLT did not accept our telemarketer registration |
| 611 | TELEMARKETER_INACTIVE / Telemarketer is inactive on the platform, ex: {QL:I} | T_Excel | `dlt_telemarketer_invalid` | ours | no | DLT did not accept our telemarketer registration |
| 612 | TELEMARKETER_BLACKLIS TED / Telemarketer is blacklisted on all platforms | T_Excel | `dlt_telemarketer_invalid` | ours | no | DLT did not accept our telemarketer registration |
| 620 | HEADER_NOT_FOUND / No record found with header (case sensitive) as primary key | T_Excel | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 621 | HEADER_INACTIVE / Header is inactive on the platform, ex: {QL:I} | T_Excel | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 622 | HEADER_BLACKLISTED / Header is blacklisted on all platforms | T_Excel | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 623 | PEID_NOT_MATCHED_WI TH_HEADER / Principle Entity Id is not matched with Header Id | T_Excel | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 630 | TEMPLATE_NOT_FOUND / No record found with Template Id as primary key/no template found | T_Excel | `dlt_template_not_registered` | sender_setup | no | This template ID is not registered on DLT |
| 631 | TEMPLATE_INACTIVE / Template is inactive on the platform, ex: {QL:I} | T_Excel | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 632 | TEMPLATE_BLACKLISTED / Template is blacklisted on all platforms | T_Excel | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 633 | TEMPLATE_NOT_MATCHE D / Template not matched for given Template ID | T_Excel | `template_body_mismatch` | sender_setup | no | The message does not match the registered template |
| 634 | HEADER_NOT_REGISTERE D_FOR_TEMPLATE / Header is not registered for the template | T_Excel | `sender_template_mismatch` | sender_setup | no | The template belongs to a different sender |
| 635 | TEMPLATE_VARIABLE_EXCEEDED_MAX_LENGTH / Valiable Length exied | T_Excel | `dlt_variable_too_long` | sender_setup | no | A variable value is longer than DLT allows |
| 636 | ERROR_IDENTIFYING_TE MPLATE / Error in identifying the template | T_Excel | `template_body_mismatch` | sender_setup | no | The message does not match the registered template |
| 637 | INVALID_TEMPLATE_ID / Received wrong Template id format or no Template id tag. | T_Excel | `dlt_template_not_registered` | sender_setup | no | This template ID is not registered on DLT |
| 642 | PE TM bind failure / Wrong hash or chain on DLT | T_Excel | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 650 | PREFERENCE_NOT_MATC HED / Blocked in preferences with MSISDN as PK. | T_Excel | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 651 | INVALID_PROMO_TIME / Block promo hours (9PM to 10AM) | T_Excel | `outside_promotional_window` | regulator | yes | Promotional messages are only allowed in this destination's permitted hours |
| 652 | SE_CATEGORY_BLOCK / SE category blocking on fully DND, if consent not available | T_Excel | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 660 | CONSENT_FAILED / General error code for Consent | T_Excel | `dlt_consent_missing` | regulator | no | The recipient's consent for this message is not recorded on DLT |
| 703 | Submit_SM_Timeout | Delivery list, S_errors | `carrier_system_error` | carrier | yes | The operator had a system error |
| 715 | Expired at BMG | Delivery list, S_errors | `delivery_expired` | carrier | yes | The operator could not deliver within the validity period. The handset was most likely off or out of coverage |
| 801 | EC_BLACKLISTED_MSISDN / The number was flagged as blocklisted in the DND (Do Not Disturb) blocklist provided by the operator, or the same er | Delivery list, S_errors | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 4000 | Redis Error | S_errors, DLT error codes | `carrier_system_error` | carrier | yes | The operator had a system error |
| 4001 | Redis Timeout | S_errors, DLT error codes | `carrier_system_error` | carrier | yes | The operator had a system error |
| 4002 | RDS_NOT_IN_DB | S_errors | `carrier_system_error` | carrier | yes | The operator had a system error |
| 4004 | RDS_CONT_ERR | S_errors | `carrier_system_error` | carrier | yes | The operator had a system error |
| 5101 | FULLY BLOCKED or PROMO BLOCKED | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5102 | FAILED DUE TO PREFERENCE CATEGORY | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5103 | FAILED DUE TO PREFERENCE COMMUNICATION MODE | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5104 | PREFERNCE STATUS IS ACTIVE | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5105 | FAILED AS PREFERRED DAY IS BLOCKED | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5106 | FAILED AS PREFERRED TIME IS BLOCKED | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5107 | BLACKOUT TIME (SE or Promo Template) | S_errors, DLT error codes | `outside_promotional_window` | regulator | yes | Promotional messages are only allowed in this destination's permitted hours |
| 5108 | FAILED AS CONTENT IS PROMO & PREFERENCE STATUS IS TERMINATED | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5109 | Blocked pref ctgr matches with concent ctgr in case of Promotional | S_errors, DLT error codes | `dnd_blocked` | regulator | no | This number is on India's Do Not Disturb register |
| 5201 | If Header not active | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5202 | If Header is Blacklisted. | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5203 | If Header not found/registered | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5204 | HDR_OP_INACTIVE | DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5205 | Entity ID not matched with XML | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5206 | Alphabetic request on Promo port | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5213 | SU: Header Suspended Due to Usage | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5214 | SV: Header Suspended Due to Validity | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5215 | SC: Customer-Initiated Header Suspension | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5301 | Content Unregistered | S_errors | `dlt_template_not_registered` | sender_setup | no | This template ID is not registered on DLT |
| 5302 | Content ID Blacklisted | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5303 | Content with Unknown Header.The used content ID is not registered with the used Header | S_errors, DLT error codes | `sender_template_mismatch` | sender_setup | no | The template belongs to a different sender |
| 5304 | Content ID Not in DB. The used content ID is not registered on DLT | S_errors, DLT error codes | `dlt_template_not_registered` | sender_setup | no | This template ID is not registered on DLT |
| 5305 | Content Type Mismatched | S_errors, DLT error codes | `dlt_category_mismatch` | sender_setup | no | The template's DLT category does not match how it was sent |
| 5306 | Content ID not Active.Used template ID is blacklisted at DLT. | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5307 | Content not matched. The pushed content and the registered content is not matched | S_errors, DLT error codes | `template_body_mismatch` | sender_setup | no | The message does not match the registered template |
| 5308 | Content ID Blank | S_errors, DLT error codes | `dlt_template_not_registered` | sender_setup | no | This template ID is not registered on DLT |
| 5309 | Content ID Blacklisted by VISPL | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5310 | Content Multipart not complete | S_errors, DLT error codes | `carrier_network_error` | carrier | yes | A temporary network problem stopped the message on its way to the phone |
| 5311 | Content Inactive | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5312 | Variable Exceeded Error Getting more than permitted characters as variable value | S_errors, DLT error codes | `dlt_variable_too_long` | sender_setup | no | A variable value is longer than DLT allows |
| 5313 | SU: Template Suspended Due to Usage | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5314 | SV: Template Suspended Due to Validity | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5315 | SC: Customer-Initiated Template Suspension | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5401 | If COMM is Trans/Service Ex/Service Imp & Header is Inactive/Blacklisted | S_errors, DLT error codes | `dlt_header_invalid` | sender_setup | no | Your sender ID (header) is not active on DLT |
| 5402 | If COMM is Trans/Service Ex/Service Imp & Content_ID is Inactive | S_errors, DLT error codes | `dlt_template_inactive` | sender_setup | no | This template is blocked, inactive or suspended on DLT |
| 5403 | If COMM is Trans/Service Ex/Service Imp & Content Associated Header is Different | S_errors, DLT error codes | `sender_template_mismatch` | sender_setup | no | The template belongs to a different sender |
| 5404 | If COMM is Trans & Content is registered for some other type | S_errors, DLT error codes | `dlt_category_mismatch` | sender_setup | no | The template's DLT category does not match how it was sent |
| 5405 | If COMM is SI & Content is registered for some other type | S_errors, DLT error codes | `dlt_category_mismatch` | sender_setup | no | The template's DLT category does not match how it was sent |
| 5406 | If COMM is SE & Content is registered for some other type | S_errors, DLT error codes | `dlt_category_mismatch` | sender_setup | no | The template's DLT category does not match how it was sent |
| 5501 | Consent Not in DB | S_errors, DLT error codes | `dlt_consent_missing` | regulator | no | The recipient's consent for this message is not recorded on DLT |
| 5502 | Consent Expired | S_errors, DLT error codes | `dlt_consent_missing` | regulator | no | The recipient's consent for this message is not recorded on DLT |
| 5503 | Consent not given | S_errors, DLT error codes | `dlt_consent_missing` | regulator | no | The recipient's consent for this message is not recorded on DLT |
| 5601 | PE_TM_Hash is not valid/ not available / Blank | DLT error codes | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 5602 | PE_TM_Hash is Blacklisted | DLT error codes | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 5604 | PE_TM_Hash_Suspended | DLT error codes | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 5605 | PE_TM_HASH_Status_Is_Null | DLT error codes | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 5606 | PE_TM_Hash_PEID_Not_Match | DLT error codes | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 5607 | PE_TM_TMID_Not_Found | DLT error codes | `dlt_telemarketer_invalid` | ours | no | DLT did not accept our telemarketer registration |
| 5608 | PE_TM_HASH_Empty | DLT error codes | `dlt_chain_invalid` | sender_setup | no | Your DLT account has not authorised us to deliver for you |
| 5901 | URL_NOT_FOUND | S_errors | `url_not_whitelisted` | regulator | no | A link in this message is not on your approved list |
| 5902 | URL_BLACKLISTED | S_errors | `url_not_whitelisted` | regulator | no | A link in this message is not on your approved list |
| 5903 | URL_INACTIVE | S_errors | `url_not_whitelisted` | regulator | no | A link in this message is not on your approved list |
| 7001 | Entity is inactive | S_errors, DLT error codes | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 7002 | Entity is blacklist | S_errors, DLT error codes | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 7003 | Entity not in DB | S_errors, DLT error codes | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
| 7004 | Entity ID Blank | S_errors, DLT error codes | `dlt_entity_invalid` | sender_setup | no | Your DLT business registration (PE ID) was not accepted |
