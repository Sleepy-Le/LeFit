ALTER TABLE chat_messages
    DROP COLUMN plan_id,
    DROP COLUMN structured_result;

DROP TABLE IF EXISTS training_plans;