package service

import (
	"context"
	"sort"
	"time"

	profiledto "lefit/backend/internal/profile/dto"
)

var poseZone = timeFixedZone()

func (s *Service) AIPoseStats(
	ctx context.Context,
	userID uint64,
) (*profiledto.AIPoseStats, error) {
	sessions, err := s.repo.RecentFinishedSessions(ctx, userID, 5)
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		return &profiledto.AIPoseStats{
			Available:      false,
			Reason:         "NO_POSE_RECORDS",
			RecentSessions: []profiledto.AIPoseSession{},
			ProblemTop3:    []string{},
		}, nil
	}
	ids := make([]uint64, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	codesBySession, err := s.repo.IssueCodesForSessions(ctx, ids)
	if err != nil {
		return nil, err
	}
	recent := make([]profiledto.AIPoseSession, 0, len(sessions))
	counts := make(map[string]int)
	var qualitySum float64
	var qualityCount int
	for _, session := range sessions {
		problems := codesBySession[session.ID]
		if problems == nil {
			problems = []string{}
		}
		sort.Strings(problems)
		for _, code := range problems {
			counts[code] += 1
		}
		if session.QualityScore != nil {
			qualitySum += *session.QualityScore
			qualityCount += 1
		}
		recent = append(recent, profiledto.AIPoseSession{
			SessionID:    session.ID,
			Date:         session.StartedAt.In(poseZone).Format("2006-01-02"),
			QualityScore: session.QualityScore,
			Problems:     problems,
		})
	}
	top := make([]string, 0, len(counts))
	for code := range counts {
		top = append(top, code)
	}
	sort.Slice(top, func(i, j int) bool {
		if counts[top[i]] != counts[top[j]] {
			return counts[top[i]] > counts[top[j]]
		}
		return top[i] < top[j]
	})
	if len(top) > 3 {
		top = top[:3]
	}
	var average *float64
	if qualityCount > 0 {
		value := qualitySum / float64(qualityCount)
		average = &value
	}
	return &profiledto.AIPoseStats{
		Available:       true,
		RecentSessions:  recent,
		ProblemTop3:     top,
		AvgQualityScore: average,
	}, nil
}

func timeFixedZone() *time.Location {
	return time.FixedZone("Asia/Shanghai", 8*60*60)
}
