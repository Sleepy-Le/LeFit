package ossstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// SweepPrivate may only be called for a retired, non-shared USER namespace.
func (s *Store) SweepPrivate(ctx context.Context, env string, uid uint64) error {
	if uid == 0 || !regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$").MatchString(env) {
		return errors.New("invalid owner prefix")
	}
	root := fmt.Sprintf("%s/%d/", env, uid)
	for _, prefix := range []string{root, "staging/" + root} {
		if err := s.sweepPrefix(ctx, prefix); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) sweepPrefix(ctx context.Context, prefix string) error {
	arn := fmt.Sprintf("acs:oss:*:%s:%s", s.accountID, s.bucketName)
	policy, err := json.Marshal(map[string]any{"Version": "1", "Statement": []map[string]any{
		{"Effect": "Allow", "Action": []string{"oss:ListObjectVersions", "oss:ListObjects"}, "Resource": []string{arn}, "Condition": map[string]any{"StringEquals": map[string]string{"oss:Prefix": prefix}}},
		{"Effect": "Allow", "Action": []string{"oss:DeleteObject", "oss:DeleteObjectVersion"}, "Resource": []string{arn + "/" + prefix + "*"}},
	}})
	if err != nil {
		return err
	}
	creds, err := s.assumePolicy(string(policy), "lefit-clean", 900)
	if err != nil {
		return err
	}
	client, err := oss.New(s.endpoint, creds.AccessKeyID, creds.AccessKeySecret, oss.SecurityToken(creds.SecurityToken), oss.Timeout(10, 30))
	if err != nil {
		return err
	}
	b, err := client.Bucket(s.bucketName)
	if err != nil {
		return err
	}
	return sweepVersions(ctx, b, prefix)
}

func sweepVersions(ctx context.Context, b *oss.Bucket, prefix string) error {
	remove := func(key, version string) error {
		if !strings.HasPrefix(key, prefix) {
			return errors.New("unexpected object")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		opts := []oss.Option{oss.WithContext(ctx)}
		if version != "" {
			opts = append(opts, oss.VersionId(version))
		}
		return b.DeleteObject(key, opts...)
	}
	// Always restart on page one. Deleting while advancing markers can skip rows.
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		page, err := b.ListObjectVersions(oss.Prefix(prefix), oss.WithContext(ctx))
		if err != nil {
			return err
		}
		for _, v := range page.ObjectVersions {
			if err := remove(v.Key, v.VersionId); err != nil {
				return err
			}
		}
		for _, v := range page.ObjectDeleteMarkers {
			if v.VersionId == "" {
				return errors.New("unknown marker")
			}
			if err := remove(v.Key, v.VersionId); err != nil {
				return err
			}
		}
		if len(page.ObjectVersions)+len(page.ObjectDeleteMarkers) == 0 {
			current, err := b.ListObjects(oss.Prefix(prefix), oss.WithContext(ctx))
			if err != nil {
				return err
			}
			if page.IsTruncated || current.IsTruncated || len(current.Objects) > 0 {
				return errors.New("scan incomplete")
			}
			return nil
		}
	}
}
