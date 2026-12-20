package daily

import "time"

// Test-only access for the cross-package workout and daily integration suite.
func (s *Service) SetTestClock(clock func() time.Time) { s.now = clock }

var TestConflictError = conflict
var TestZone = zone
var RegularAnswers = regular
