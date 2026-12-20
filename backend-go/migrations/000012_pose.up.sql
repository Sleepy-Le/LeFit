CREATE TABLE pose_rule_configs (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    action_type VARCHAR(16) NOT NULL COMMENT 'squat/pushup/plank',
    version VARCHAR(32) NOT NULL,
    config_json JSON NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'draft' COMMENT 'draft/published/archived',
    published_at DATETIME(3) NULL,
    created_by BIGINT UNSIGNED NULL COMMENT 'NULL 表示系统种子',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_pose_rule_configs_action_version (action_type, version),
    KEY idx_pose_rule_configs_action_status (action_type, status, published_at),
    CONSTRAINT fk_pose_rule_configs_created_by
        FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT chk_pose_rule_configs_action
        CHECK (action_type IN ('squat', 'pushup', 'plank')),
    CONSTRAINT chk_pose_rule_configs_status
        CHECK (status IN ('draft', 'published', 'archived'))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE pose_sessions (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    action_type VARCHAR(16) NOT NULL COMMENT 'squat/pushup/plank',
    view_angle VARCHAR(16) NOT NULL COMMENT 'front/side/top',
    rule_version VARCHAR(32) NOT NULL,
    started_at DATETIME(3) NOT NULL,
    ended_at DATETIME(3) NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active' COMMENT 'active/finished/expired',
    total_reps INT UNSIGNED NOT NULL DEFAULT 0,
    valid_duration_ms BIGINT UNSIGNED NOT NULL DEFAULT 0,
    planned_duration_ms INT UNSIGNED NULL COMMENT '仅平板支撑',
    quality_score DECIMAL(5, 2) NULL,
    data_status VARCHAR(16) NOT NULL DEFAULT 'complete' COMMENT 'complete/degraded',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_pose_sessions_user_list (user_id, started_at, id),
    KEY idx_pose_sessions_user_action (user_id, action_type, started_at, id),
    KEY idx_pose_sessions_status_started (status, started_at),
    CONSTRAINT fk_pose_sessions_user
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT chk_pose_sessions_action
        CHECK (action_type IN ('squat', 'pushup', 'plank')),
    CONSTRAINT chk_pose_sessions_view
        CHECK (view_angle IN ('front', 'side', 'top')),
    CONSTRAINT chk_pose_sessions_status
        CHECK (status IN ('active', 'finished', 'expired')),
    CONSTRAINT chk_pose_sessions_data_status
        CHECK (data_status IN ('complete', 'degraded')),
    CONSTRAINT chk_pose_sessions_quality
        CHECK (quality_score IS NULL OR (quality_score >= 0 AND quality_score <= 100)),
    CONSTRAINT chk_pose_sessions_planned
        CHECK (
            (action_type = 'plank' AND planned_duration_ms BETWEEN 10000 AND 600000)
            OR (action_type <> 'plank' AND planned_duration_ms IS NULL)
        )
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE pose_session_sets (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    session_id BIGINT UNSIGNED NOT NULL,
    set_index INT UNSIGNED NOT NULL,
    reps INT UNSIGNED NOT NULL DEFAULT 0,
    min_angle DECIMAL(5, 2) NULL,
    duration_ms BIGINT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_pose_session_sets_session_set (session_id, set_index),
    CONSTRAINT fk_pose_session_sets_session
        FOREIGN KEY (session_id) REFERENCES pose_sessions (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE pose_rep_events (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    session_id BIGINT UNSIGNED NOT NULL,
    set_index INT UNSIGNED NOT NULL,
    rep_index INT UNSIGNED NOT NULL,
    min_angle DECIMAL(5, 2) NOT NULL,
    duration_ms BIGINT UNSIGNED NOT NULL,
    hit_high TINYINT(1) NOT NULL DEFAULT 0,
    issue_codes JSON NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_pose_rep_events_session_set_rep (session_id, set_index, rep_index),
    KEY idx_pose_rep_events_session_set (session_id, set_index),
    CONSTRAINT fk_pose_rep_events_session
        FOREIGN KEY (session_id) REFERENCES pose_sessions (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE pose_issue_events (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    session_id BIGINT UNSIGNED NOT NULL,
    code VARCHAR(32) NOT NULL,
    severity VARCHAR(8) NOT NULL COMMENT 'low/medium/high',
    started_at_ms BIGINT UNSIGNED NOT NULL,
    duration_frames INT UNSIGNED NOT NULL,
    set_index INT UNSIGNED NOT NULL,
    rep_index INT UNSIGNED NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_pose_issue_events_session_code (session_id, code),
    KEY idx_pose_issue_events_session_set (session_id, set_index),
    CONSTRAINT fk_pose_issue_events_session
        FOREIGN KEY (session_id) REFERENCES pose_sessions (id) ON DELETE CASCADE,
    CONSTRAINT chk_pose_issue_events_severity
        CHECK (severity IN ('low', 'medium', 'high'))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE pose_event_batches (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    session_id BIGINT UNSIGNED NOT NULL,
    seq INT UNSIGNED NOT NULL,
    set_index INT UNSIGNED NOT NULL,
    payload_sha256 CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    valid_duration_ms BIGINT UNSIGNED NOT NULL DEFAULT 0,
    rep_count INT UNSIGNED NOT NULL DEFAULT 0,
    issue_count INT UNSIGNED NOT NULL DEFAULT 0,
    abandoned_count INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_pose_event_batches_session_seq (session_id, seq),
    CONSTRAINT fk_pose_event_batches_session
        FOREIGN KEY (session_id) REFERENCES pose_sessions (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE pose_reports (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    session_id BIGINT UNSIGNED NOT NULL,
    stats_json JSON NOT NULL,
    ai_comment TEXT NULL,
    model_name VARCHAR(128) NULL,
    data_status VARCHAR(16) NOT NULL COMMENT 'complete/degraded',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_pose_reports_session (session_id),
    CONSTRAINT fk_pose_reports_session
        FOREIGN KEY (session_id) REFERENCES pose_sessions (id) ON DELETE CASCADE,
    CONSTRAINT chk_pose_reports_data_status
        CHECK (data_status IN ('complete', 'degraded'))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

INSERT INTO pose_rule_configs (action_type, version, status, published_at, created_by, config_json)
VALUES
('squat', 'squat-v1', 'published', CURRENT_TIMESTAMP(3), NULL, '{
  "schema_version": 1,
  "action_type": "squat",
  "display_name": "深蹲",
  "view": {"recommended": "front", "hint": "建议正面偏 30–45°"},
  "setup": {"visibility_min": 0.6, "hold_seconds": 3, "frame_margin": 0.05},
  "counting": {"up_angle": 160, "down_angle": 110, "consecutive_frames": 3},
  "depth_threshold_angle": 100,
  "abandon_after_ms": 8000,
  "rules": {
    "knee_valgus": {"severity": "high", "frames": 4, "threshold_ratio": 0.35, "message": "膝盖向内扣，注意让膝盖与脚尖方向一致", "unsupported_views": []},
    "shallow_depth": {"severity": "medium", "min_angle_exclusive": 100, "max_angle_inclusive": 110, "message": "下蹲深度不足，尝试再蹲低一些"},
    "torso_lean": {"severity": "medium", "frames": 6, "threshold_deg": 45, "message": "躯干前倾过多，保持胸口抬起"},
    "asymmetry": {"severity": "medium", "frames": 6, "threshold_deg": 15, "message": "左右膝角度差异较大，注意两侧均匀发力"},
    "heel_lift": {"severity": "low", "frames": 5, "threshold_ratio": 0.08, "message": "脚跟抬起，尝试保持脚掌贴地"}
  }
}'),
('pushup', 'pushup-v1', 'published', CURRENT_TIMESTAMP(3), NULL, '{
  "schema_version": 1,
  "action_type": "pushup",
  "display_name": "俯卧撑",
  "view": {"recommended": "side", "hint": "建议正侧面"},
  "setup": {"visibility_min": 0.6, "hold_seconds": 3, "frame_margin": 0.05},
  "counting": {"up_angle": 160, "down_angle": 100, "consecutive_frames": 3},
  "depth_threshold_angle": 90,
  "abandon_after_ms": 8000,
  "rules": {
    "sagging_hip": {"severity": "high", "frames": 4, "threshold_deg": 160, "direction": "below", "message": "髋部下沉，收紧核心让身体保持一条直线"},
    "piked_hip": {"severity": "medium", "frames": 4, "threshold_deg": 160, "direction": "above", "message": "髋部抬高，调整身体位置保持肩髋踝成直线"},
    "shallow_rep": {"severity": "medium", "min_angle_exclusive": 90, "max_angle_inclusive": 100, "message": "下放幅度不足，尝试更低一些"},
    "forward_head": {"severity": "low", "frames": 6, "threshold_deg": 150, "message": "头部前伸，保持耳肩髋在一条直线上"},
    "flare_elbow": {"severity": "low", "frames": 4, "threshold_ratio": 0.15, "message": "肘部向外打开，注意肘部靠近身体", "unsupported_views": ["side"]}
  }
}'),
('plank', 'plank-v1', 'published', CURRENT_TIMESTAMP(3), NULL, '{
  "schema_version": 1,
  "action_type": "plank",
  "display_name": "平板支撑",
  "view": {"recommended": "side", "hint": "建议正侧面"},
  "setup": {"visibility_min": 0.6, "hold_seconds": 3, "frame_margin": 0.05},
  "hold": {"angle_deviation_deg": 12, "stability_window_seconds": 3, "instability_std": 0.015, "start_hold_seconds": 2, "pause_after_seconds": 1.5, "evaluate_every_seconds": 3},
  "rules": {
    "hip_sag": {"severity": "high", "seconds": 1.5, "threshold_deg": 12, "direction": "below", "message": "髋部下沉，收紧核心"},
    "hip_pike": {"severity": "medium", "seconds": 1.5, "threshold_deg": 12, "direction": "above", "message": "髋部抬高，调整到肩髋踝成直线"},
    "instability": {"severity": "low", "window_seconds": 3, "threshold_std": 0.015, "evaluate_every_seconds": 3, "message": "身体晃动较大，保持核心稳定"},
    "head_drop": {"severity": "low", "seconds": 2, "message": "头部下垂，保持颈部自然伸展"}
  }
}');