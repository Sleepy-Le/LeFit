ALTER TABLE workout_sets DROP INDEX uq_pose_import, DROP COLUMN pose_set_index;
ALTER TABLE pose_sessions DROP INDEX idx_pose_move, DROP COLUMN move_id, DROP COLUMN workout_id;
