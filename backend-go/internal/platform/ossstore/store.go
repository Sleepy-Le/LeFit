package ossstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	sts "github.com/alibabacloud-go/sts-20150401/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/google/uuid"
)

var (
	ErrObjectNotFound = errors.New("oss object not found")
	ErrImageInvalid   = errors.New("oss object is not a valid image")
)

type Options struct {
	Endpoint        string
	PublicEndpoint  string
	Region          string
	Bucket          string
	STSRoleARN      string
	STSEndpoint     string
	AccessKeyID     string
	AccessKeySecret string
	PresignTTL      time.Duration
}

type TemporaryCredentials struct {
	AccessKeyID     string
	AccessKeySecret string
	SecurityToken   string
	Expiration      time.Time
}

type ObjectMeta struct {
	SizeBytes   int64
	ContentType string
	ETag        string
}

type ImageInfo struct {
	Width  int
	Height int
	Format string
}

type Store struct {
	endpoint       string
	sts            *sts.Client
	bucketName     string
	publicEndpoint string
	roleARN        string
	accountID      string
	presignTTL     time.Duration
}

func New(options Options) (*Store, error) {
	endpoint := normalizeEndpoint(options.Endpoint)
	if endpoint == "" {
		return nil, errors.New("oss endpoint is required")
	}
	publicEndpoint := normalizeEndpoint(options.PublicEndpoint)
	if publicEndpoint == "" {
		publicEndpoint = derivePublicEndpoint(endpoint)
	}
	if strings.TrimSpace(options.Bucket) == "" {
		return nil, errors.New("oss bucket is required")
	}
	roleARN := strings.TrimSpace(options.STSRoleARN)
	accountID, err := accountIDFromRoleARN(roleARN)
	if err != nil {
		return nil, err
	}

	stsEndpoint := strings.TrimSpace(options.STSEndpoint)
	if stsEndpoint == "" {
		stsEndpoint = fmt.Sprintf("sts.%s.aliyuncs.com", strings.TrimSpace(options.Region))
	}
	stsClient, err := sts.NewClient(&openapiutil.Config{
		AccessKeyId:     tea.String(options.AccessKeyID),
		AccessKeySecret: tea.String(options.AccessKeySecret),
		Endpoint:        tea.String(stsEndpoint),
		RegionId:        tea.String(options.Region),
		ConnectTimeout:  tea.Int(10000),
		ReadTimeout:     tea.Int(30000),
		IdleTimeout:     tea.Int(60000),
	})
	if err != nil {
		return nil, fmt.Errorf("create sts client: %w", err)
	}

	presignTTL := options.PresignTTL
	if presignTTL <= 0 || presignTTL > 15*time.Minute {
		presignTTL = 15 * time.Minute
	}
	return &Store{
		endpoint:       endpoint,
		sts:            stsClient,
		bucketName:     options.Bucket,
		publicEndpoint: publicEndpoint,
		roleARN:        roleARN,
		accountID:      accountID,
		presignTTL:     presignTTL,
	}, nil
}

func (s *Store) Bucket() string { return s.bucketName }

func (s *Store) PublicEndpoint() string { return s.publicEndpoint }

func (s *Store) PresignTTL() time.Duration { return s.presignTTL }

func (s *Store) AssumePutObject(
	ctx context.Context,
	objectKey, sessionName string,
	ttl time.Duration,
) (*TemporaryCredentials, error) {
	return s.assumeObjectActions(
		ctx, []string{"oss:PutObject"}, objectKey, sessionName, ttl,
	)
}

func (s *Store) AssumeGetObject(
	ctx context.Context,
	objectKey, sessionName string,
	ttl time.Duration,
) (*TemporaryCredentials, error) {
	return s.assumeObjectActions(
		ctx, []string{"oss:GetObject"}, objectKey, sessionName, ttl,
	)
}

func (s *Store) AssumeDeleteObject(
	ctx context.Context,
	objectKey, sessionName string,
	ttl time.Duration,
) (*TemporaryCredentials, error) {
	return s.assumeObjectActions(
		ctx, []string{"oss:DeleteObject"}, objectKey, sessionName, ttl,
	)
}

func (s *Store) assumeObjectActions(
	ctx context.Context,
	actions []string,
	objectKey, sessionName string,
	ttl time.Duration,
) (*TemporaryCredentials, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	duration := int64(ttl / time.Second)
	if duration < 900 {
		duration = 900
	}
	if duration > 3600 {
		duration = 3600
	}
	policy, err := buildObjectActionsPolicy(s.accountID, s.bucketName, objectKey, actions)
	if err != nil {
		return nil, err
	}
	return s.assumePolicy(policy, sessionName, duration)
}

func (s *Store) assumePolicy(policy, sessionName string, duration int64) (*TemporaryCredentials, error) {
	response, err := s.sts.AssumeRole(&sts.AssumeRoleRequest{
		RoleArn:         tea.String(s.roleARN),
		RoleSessionName: tea.String(sessionName),
		DurationSeconds: tea.Int64(duration),
		Policy:          tea.String(policy),
	})
	if err != nil {
		return nil, fmt.Errorf("assume role: %w", err)
	}
	credentials := response.GetBody().GetCredentials()
	if credentials == nil ||
		tea.StringValue(credentials.AccessKeyId) == "" ||
		tea.StringValue(credentials.AccessKeySecret) == "" ||
		tea.StringValue(credentials.SecurityToken) == "" {
		return nil, errors.New("sts response missing credentials")
	}
	expiration, err := time.Parse(time.RFC3339, tea.StringValue(credentials.Expiration))
	if err != nil {
		return nil, fmt.Errorf("parse sts expiration: %w", err)
	}
	return &TemporaryCredentials{
		AccessKeyID:     tea.StringValue(credentials.AccessKeyId),
		AccessKeySecret: tea.StringValue(credentials.AccessKeySecret),
		SecurityToken:   tea.StringValue(credentials.SecurityToken),
		Expiration:      expiration,
	}, nil
}

func (s *Store) temporaryBucket(
	ctx context.Context,
	endpoint, objectKey, sessionName string,
) (*oss.Bucket, error) {
	return s.temporaryBucketFor(
		ctx, endpoint, objectKey, sessionName, []string{"oss:GetObject"},
	)
}

func (s *Store) temporaryBucketFor(
	ctx context.Context,
	endpoint, objectKey, sessionName string,
	actions []string,
) (*oss.Bucket, error) {
	credentials, err := s.assumeObjectActions(
		ctx, actions, objectKey, sessionName, 5*time.Minute,
	)
	if err != nil {
		return nil, fmt.Errorf("assume object credentials: %w", err)
	}
	client, err := oss.New(
		endpoint,
		credentials.AccessKeyID,
		credentials.AccessKeySecret,
		oss.SecurityToken(credentials.SecurityToken),
		oss.Timeout(10, 30),
	)
	if err != nil {
		return nil, fmt.Errorf("create object client: %w", err)
	}
	bucket, err := client.Bucket(s.bucketName)
	if err != nil {
		return nil, fmt.Errorf("open object bucket: %w", err)
	}
	return bucket, nil
}

func (s *Store) HeadObject(ctx context.Context, objectKey string) (*ObjectMeta, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bucket, err := s.temporaryBucket(ctx, s.endpoint, objectKey, "lefit-head")
	if err != nil {
		return nil, err
	}
	header, err := bucket.GetObjectDetailedMeta(objectKey)
	if err != nil {
		return nil, mapNotFound(err)
	}
	size, err := strconv.ParseInt(header.Get("Content-Length"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parse object size: %w", err)
	}
	return &ObjectMeta{
		SizeBytes:   size,
		ContentType: header.Get("Content-Type"),
		ETag:        strings.Trim(header.Get("ETag"), `"`),
	}, nil
}

func (s *Store) ReadObject(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bucket, err := s.temporaryBucket(ctx, s.endpoint, objectKey, "lefit-read")
	if err != nil {
		return nil, err
	}
	reader, err := bucket.GetObject(objectKey)
	if err != nil {
		return nil, mapNotFound(err)
	}
	return reader, nil
}

func (s *Store) DeleteObject(ctx context.Context, objectKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bucket, err := s.temporaryBucketFor(
		ctx, s.endpoint, objectKey, "lefit-delete", []string{"oss:DeleteObject"},
	)
	if err != nil {
		return err
	}
	if err := bucket.DeleteObject(objectKey); err != nil {
		return mapNotFound(err)
	}
	return nil
}

func (s *Store) SignGetURL(ctx context.Context, objectKey string, ttl time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	seconds := int64(ttl / time.Second)
	if seconds <= 0 {
		seconds = int64(s.presignTTL / time.Second)
	}
	if seconds > 900 {
		seconds = 900
	}
	bucket, err := s.temporaryBucket(ctx, s.publicEndpoint, objectKey, "lefit-sign")
	if err != nil {
		return "", err
	}
	signed, err := bucket.SignURL(objectKey, oss.HTTPGet, seconds)
	if err != nil {
		return "", fmt.Errorf("sign object url: %w", err)
	}
	return signed, nil
}

func (s *Store) PutObject(
	ctx context.Context,
	objectKey string,
	reader io.Reader,
	size int64,
	contentType string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bucket, err := s.temporaryBucketFor(
		ctx, s.endpoint, objectKey, "lefit-put", []string{"oss:PutObject"},
	)
	if err != nil {
		return err
	}
	options := []oss.Option{oss.ContentType(contentType)}
	if size > 0 {
		options = append(options, oss.ContentLength(size))
	}
	if err := bucket.PutObject(objectKey, reader, options...); err != nil {
		return fmt.Errorf("put oss object: %w", err)
	}
	return nil
}

func (s *Store) ObjectExists(ctx context.Context, objectKey string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	bucket, err := s.temporaryBucket(ctx, s.endpoint, objectKey, "lefit-exists")
	if err != nil {
		return false, err
	}
	exists, err := bucket.IsObjectExist(objectKey)
	if err != nil {
		return false, fmt.Errorf("check oss object: %w", err)
	}
	return exists, nil
}

func (s *Store) ProbeWritable(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	objectKey := "health/readyz-" + uuid.NewString()
	if err := s.PutObject(ctx, objectKey, bytes.NewReader([]byte("ok")), 2, "text/plain"); err != nil {
		return fmt.Errorf("write oss probe: %w", err)
	}
	if err := s.DeleteObject(ctx, objectKey); err != nil {
		return fmt.Errorf("delete oss probe: %w", err)
	}
	return nil
}

func (s *Store) ImageInfo(ctx context.Context, objectKey string) (*ImageInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bucket, err := s.temporaryBucket(ctx, s.endpoint, objectKey, "lefit-image")
	if err != nil {
		return nil, err
	}
	reader, err := bucket.GetObject(objectKey, oss.Process("image/info"))
	if err != nil {
		var serviceErr oss.ServiceError
		if errors.As(err, &serviceErr) {
			switch {
			case serviceErr.StatusCode == 404:
				return nil, ErrObjectNotFound
			case serviceErr.StatusCode >= 400 && serviceErr.StatusCode < 500:
				return nil, ErrImageInvalid
			}
		}
		return nil, err
	}
	defer func() { _ = reader.Close() }()

	var payload struct {
		ImageWidth struct {
			Value string `json:"value"`
		} `json:"ImageWidth"`
		ImageHeight struct {
			Value string `json:"value"`
		} `json:"ImageHeight"`
		Format struct {
			Value string `json:"value"`
		} `json:"Format"`
	}
	if err := json.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode image info: %w", err)
	}
	width, err := strconv.Atoi(payload.ImageWidth.Value)
	if err != nil {
		return nil, fmt.Errorf("parse image width: %w", err)
	}
	height, err := strconv.Atoi(payload.ImageHeight.Value)
	if err != nil {
		return nil, fmt.Errorf("parse image height: %w", err)
	}
	return &ImageInfo{
		Width:  width,
		Height: height,
		Format: strings.ToLower(payload.Format.Value),
	}, nil
}

func accountIDFromRoleARN(arn string) (string, error) {
	parts := strings.Split(strings.TrimSpace(arn), ":")
	if len(parts) < 5 ||
		parts[0] != "acs" ||
		parts[1] != "ram" ||
		strings.TrimSpace(parts[3]) == "" ||
		!strings.HasPrefix(parts[4], "role/") {
		return "", errors.New("oss.sts_role_arn must be acs:ram::<account-id>:role/<role-name>")
	}
	return parts[3], nil
}

func buildPutObjectPolicy(accountID, bucketName, objectKey string) (string, error) {
	return buildObjectActionsPolicy(
		accountID, bucketName, objectKey, []string{"oss:PutObject"},
	)
}

func buildGetObjectPolicy(accountID, bucketName, objectKey string) (string, error) {
	return buildObjectActionsPolicy(
		accountID, bucketName, objectKey, []string{"oss:GetObject"},
	)
}

func buildObjectPolicy(accountID, bucketName, objectKey, action string) (string, error) {
	return buildObjectActionsPolicy(
		accountID, bucketName, objectKey, []string{action},
	)
}

func buildObjectActionsPolicy(
	accountID, bucketName, objectKey string,
	actions []string,
) (string, error) {
	resource := fmt.Sprintf("acs:oss:*:%s:%s/%s", accountID, bucketName, objectKey)
	payload := map[string]any{
		"Version": "1",
		"Statement": []map[string]any{
			{
				"Effect":   "Allow",
				"Action":   actions,
				"Resource": []string{resource},
			},
		},
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode sts policy: %w", err)
	}
	return string(encoded), nil
}

func normalizeEndpoint(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func derivePublicEndpoint(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	parsed.Host = strings.Replace(parsed.Host, "-internal.", ".", 1)
	return parsed.String()
}

func mapNotFound(err error) error {
	var serviceErr oss.ServiceError
	if errors.As(err, &serviceErr) && serviceErr.StatusCode == 404 {
		return ErrObjectNotFound
	}
	if strings.Contains(strings.ToLower(err.Error()), "not found") {
		return ErrObjectNotFound
	}
	return err
}
