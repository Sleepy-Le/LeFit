package apperr

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogValueRedactsCause(t *testing.T) {
	cause := errors.New(`Head "https://oss.example/dev%2Fsecret.md?Signature=abc&OSSAccessKeyId=LTAIsecret": timeout`)
	err := ErrFileStorageUnavailable.WithCause(cause)

	value := LogValue(err)

	require.Equal(t, "FILE_STORAGE_UNAVAILABLE", value)
	require.NotContains(t, value, "secret.md")
	require.NotContains(t, value, "Signature")
	require.NotContains(t, value, "LTAI")
}

func TestLogValueUsesTypeForUnknownErrors(t *testing.T) {
	require.Contains(t, LogValue(errors.New("boom")), "*errors.errorString")
	require.Empty(t, LogValue(nil))
}
