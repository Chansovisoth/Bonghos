ALTER TABLE notification_bot_destinations ADD COLUMN approved INTEGER NOT NULL DEFAULT 0 CHECK (approved IN (0,1));

-- Destinations with explicit routes were already selected in the panel.
UPDATE notification_bot_destinations AS d SET approved=1 WHERE EXISTS (
    SELECT 1 FROM notification_bot_routes AS r
    WHERE r.bot_id=d.bot_id AND r.destination_id=d.destination_id
      AND r.thread_id=d.thread_id AND r.legacy=0
);
