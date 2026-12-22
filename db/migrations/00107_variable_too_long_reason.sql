-- +goose Up

-- The gate's refusal for a template variable longer than the carrier takes:
-- Airtel's 30 characters (validation error #15), refused before the hold
-- instead of after the send. Channel-neutral, like the rest of our refusals.
INSERT INTO failure_reasons (id, channel, source, match_kind, match_value, layer, code, title,
    fix, fix_kind, retryable) VALUES
('fr-0151', NULL, 'gate', 'exact', 'variable_too_long', 'ours', 'variable_too_long',
 'A variable''s value is longer than the carrier accepts',
 'Shorten the value to 30 characters or fewer (Airtel RCS). A link belongs in a button, not a text variable.',
 'templates', false)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM failure_reasons WHERE id = 'fr-0151';
