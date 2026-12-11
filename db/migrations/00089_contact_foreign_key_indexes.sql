-- +goose Up

-- Deleting a contact cascades into every table that names it. Without an index
-- on the naming column each cascade is a sequential scan, so removing a list of
-- a hundred thousand contacts scanned contact_list_members a hundred thousand
-- times: measured at over seven minutes for one load-test tenant, and growing
-- with the square of the list. contact_list_members already had an index
-- named contact_list_members_contact, on (tenant_id, contact_id): a delete by
-- contact_id alone cannot use it, hence a new name.
CREATE INDEX IF NOT EXISTS contact_list_members_by_contact ON contact_list_members (contact_id);
CREATE INDEX IF NOT EXISTS conversations_contact ON conversations (contact_id);
CREATE INDEX IF NOT EXISTS journey_enrollments_contact ON journey_enrollments (contact_id);
CREATE INDEX IF NOT EXISTS withheld_contacts_contact ON withheld_contacts (contact_id);

-- +goose Down
DROP INDEX IF EXISTS contact_list_members_by_contact;
DROP INDEX IF EXISTS conversations_contact;
DROP INDEX IF EXISTS journey_enrollments_contact;
DROP INDEX IF EXISTS withheld_contacts_contact;
