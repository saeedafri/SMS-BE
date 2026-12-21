-- campaign_counts is fed by the campaign_counts_from_events materialized view.
-- Deduplicating a retried insert into message_events (014) does not stop the
-- view from running on the retried block: the view's own target needs a
-- deduplication window, and the insert needs
-- deduplicate_blocks_in_dependent_materialized_views=1 (store.dedupSettings).
-- Without both, a retried MessageWriter flush added its deltas twice
-- (measured: delivered = 2 for one delivered message). Idempotent.
ALTER TABLE campaign_counts MODIFY SETTING non_replicated_deduplication_window = 10000;
