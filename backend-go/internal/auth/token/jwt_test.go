package token

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestIssueAndParse(t *testing.T) {
	manager := NewManager(testSecret, 15*time.Minute)

	raw, expiresAt, err := manager.Issue(42, "USER", time.Now())
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(15*time.Minute), expiresAt, 2*time.Second)

	claims, err := manager.Parse(raw)
	require.NoError(t, err)
	require.Equal(t, uint64(42), claims.UserID)
	require.Equal(t, "USER", claims.Role)
}

func TestParseRejectsExpiredToken(t *testing.T) {
	manager := NewManager(testSecret, 15*time.Minute)
	raw, _, err := manager.Issue(1, "USER", time.Now().Add(-time.Hour))
	require.NoError(t, err)

	claims, err := manager.Parse(raw)

	require.Nil(t, claims)
	require.ErrorIs(t, err, ErrTokenExpired)
}

func TestParseRejectsWrongSecret(t *testing.T) {
	issuer := NewManager(testSecret, 15*time.Minute)
	raw, _, err := issuer.Issue(1, "USER", time.Now())
	require.NoError(t, err)

	parser := NewManager("ffffffffffffffffffffffffffffffff", 15*time.Minute)
	claims, err := parser.Parse(raw)

	require.Nil(t, claims)
	require.ErrorIs(t, err, ErrTokenInvalid)
}

func TestParseRejectsGarbage(t *testing.T) {
	manager := NewManager(testSecret, 15*time.Minute)

	claims, err := manager.Parse("not-a-jwt")

	require.Nil(t, claims)
	require.ErrorIs(t, err, ErrTokenInvalid)
}
