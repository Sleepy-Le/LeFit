package ossstore

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/stretchr/testify/require"
)

// Real SDK requests, synthetic loopback bucket. Never issue STS credentials.
func TestVersionsAndPrefix(t *testing.T) {
	for _, outside := range []bool{false, true} {
		prefix := "lab/7/"
		key := prefix + "file.png"
		if outside {
			key = "lab/70/shared.png"
		}
		deleted := map[string]bool{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if r.Method == "DELETE" {
				if r.URL.Path != "/testbucket/lab/7/file.png" {
					t.Error("object outside scope")
				}
				deleted[q.Get("versionId")] = true
				w.WriteHeader(204)
				return
			}
			if q.Get("prefix") != prefix {
				t.Error("wrong prefix")
			}
			w.Header().Set("Content-Type", "application/xml")
			if !q.Has("versions") {
				fmt.Fprint(w, "<ListBucketResult/>")
				return
			}
			fmt.Fprint(w, "<ListVersionsResult>")
			if !deleted["v1"] {
				fmt.Fprintf(w, "<Version><Key>%s</Key><VersionId>v1</VersionId></Version>", key)
			}
			if !deleted["v2"] {
				fmt.Fprintf(w, "<DeleteMarker><Key>%s</Key><VersionId>v2</VersionId></DeleteMarker>", key)
			}
			fmt.Fprint(w, "</ListVersionsResult>")
		}))
		client, err := oss.New(server.URL, "test", "test")
		require.NoError(t, err)
		bucket, err := client.Bucket("testbucket")
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		err = sweepVersions(ctx, bucket, prefix)
		cancel()
		server.Close()
		if outside {
			require.Error(t, err)
			require.Empty(t, deleted)
		} else {
			require.NoError(t, err)
			require.Equal(t, map[string]bool{"v1": true, "v2": true}, deleted)
		}
	}
}
