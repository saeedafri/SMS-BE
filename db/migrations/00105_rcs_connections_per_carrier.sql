-- +goose Up

-- Several live accounts per RCS operator.
--
-- The RCS ceiling is the TPS each carrier grants per ACCOUNT (Airtel 40 per
-- customer id by default, Jio 200 per account), and no carrier offers a bulk
-- send, so capacity grows only by holding more accounts: 500 crore a day is
-- on the order of 246 Airtel customer ids at 300 TPS or 445 Jio accounts at
-- 200 (carrier-apis.md §2). One active account per operator, the rule 00053
-- made, capped Relay at a single contract per carrier.
--
-- 00053 feared that a delivery report could not say which account sent its
-- message. It does not need to: a report is matched by the carrier's own
-- reference through message_refs (CARRIER:ref), and those references are
-- unique across the carrier's platform (Airtel's messageRequestId, Jio's and
-- Vi's messageId, which is Relay's own message id), whichever account sent.
DROP INDEX rcs_connections_one_active;

-- The carrier agent ids (Airtel agentId, Vi botId, Jio assistantId) this
-- account sends for. An agent is launched under one carrier account — an
-- Airtel agent is linked to one customer id and sub-account and refused on
-- any other ("Agent is not linked with this subAccountId", Airtel IQ
-- validation error 6) — so a send goes out on an account that lists its
-- agent. Several accounts listing the same agent share its traffic in
-- proportion to their TPS. Empty means "any agent no other account claims",
-- which is how every existing single account keeps working unchanged. A Jio
-- account also claims the assistants it holds secrets for.
--
-- Platform configuration with no tenant (00053): no row-level security by
-- design; sms_app's grants from 00053 cover the column. Set through
-- `operator-admin rcs-connection agents`.
ALTER TABLE rcs_connections
    ADD COLUMN agents text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE rcs_connections DROP COLUMN agents;
-- Fails while two accounts of one operator are active: disable the extra
-- ones first, which is what going back to one account per operator means.
CREATE UNIQUE INDEX rcs_connections_one_active
    ON rcs_connections (vendor, environment) WHERE status = 'active';
