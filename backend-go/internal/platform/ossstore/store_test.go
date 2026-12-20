package ossstore

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildPutObjectPolicyScopesToSingleKey(t *testing.T) {
	policy, err := buildPutObjectPolicy(
		"1234567890",
		"lefit-private",
		"dev/7/2026/12/6f1b4d0e.png",
	)
	require.NoError(t, err)
	t.Logf("policy: %s", policy)

	var payload struct {
		Version   string `json:"Version"`
		Statement []struct {
			Effect   string   `json:"Effect"`
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	require.NoError(t, json.Unmarshal([]byte(policy), &payload))
	require.Equal(t, "1", payload.Version)
	require.Len(t, payload.Statement, 1)
	require.Equal(t, "Allow", payload.Statement[0].Effect)
	require.Equal(t, []string{"oss:PutObject"}, payload.Statement[0].Action)
	require.Equal(t, []string{
		"acs:oss:*:1234567890:lefit-private/dev/7/2026/12/6f1b4d0e.png",
	}, payload.Statement[0].Resource)
	require.NotContains(t, policy, "oss:ListObjects")
	require.NotContains(t, policy, "oss:DeleteObject")
}

func TestBuildGetObjectPolicyScopesToSingleKey(t *testing.T) {
	policy, err := buildGetObjectPolicy(
		"1234567890",
		"lefit-private",
		"documents/2026/12/guide.md",
	)
	require.NoError(t, err)

	var payload struct {
		Version   string `json:"Version"`
		Statement []struct {
			Effect   string   `json:"Effect"`
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	require.NoError(t, json.Unmarshal([]byte(policy), &payload))
	require.Equal(t, "1", payload.Version)
	require.Len(t, payload.Statement, 1)
	require.Equal(t, "Allow", payload.Statement[0].Effect)
	require.Equal(t, []string{"oss:GetObject"}, payload.Statement[0].Action)
	require.Equal(t, []string{
		"acs:oss:*:1234567890:lefit-private/documents/2026/12/guide.md",
	}, payload.Statement[0].Resource)
	require.NotContains(t, policy, "oss:PutObject")
	require.NotContains(t, policy, "oss:ListObjects")
}

func TestAccountIDFromRoleARN(t *testing.T) {
	accountID, err := accountIDFromRoleARN("acs:ram::1234567890:role/lefit-upload")
	require.NoError(t, err)
	require.Equal(t, "1234567890", accountID)

	_, err = accountIDFromRoleARN("1234567890")
	require.Error(t, err)
}

func TestDerivePublicEndpoint(t *testing.T) {
	require.Equal(
		t,
		"https://oss-cn-hangzhou.aliyuncs.com",
		derivePublicEndpoint("https://oss-cn-hangzhou-internal.aliyuncs.com"),
	)
	require.Equal(
		t,
		"https://oss-cn-hangzhou.aliyuncs.com",
		derivePublicEndpoint("https://oss-cn-hangzhou.aliyuncs.com"),
	)
}
