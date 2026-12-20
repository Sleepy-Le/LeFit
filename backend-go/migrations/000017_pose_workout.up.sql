ALTER TABLE pose_sessions
    ADD COLUMN workout_id BIGINT UNSIGNED NULL,
    ADD COLUMN move_id BIGINT UNSIGNED NULL,
    ADD INDEX idx_pose_move (workout_id, move_id);

ALTER TABLE workout_sets
    ADD COLUMN pose_set_index INT UNSIGNED NULL,
    ADD UNIQUE KEY uq_pose_import (pose_session_id, pose_set_index);
