package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"lefit/backend/internal/file/dto"
	"lefit/backend/internal/platform/ossstore"
	"lefit/backend/internal/privacy"
)

func TestPrivateImageMySQL(t *testing.T) {
	dsn := os.Getenv("LEFIT_PHASE22_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated MySQL required")
	}
	require.Regexp(t, `@tcp\(127\.0\.0\.1:[0-9]+\)/phase22_blank\?`, dsn)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, _ := db.DB()
	defer pool.Close()
	name := fmt.Sprintf("pic%d", time.Now().UnixNano())
	require.NoError(t, db.Exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", name, name+"@example.invalid", "!").Error)
	var uid uint64
	require.NoError(t, db.Table("users").Select("id").Where("username=?", name).Scan(&uid).Error)
	var rev uint64
	require.NoError(t, privacy.Change(db, uid, privacy.Decision{Purpose: "photo", Action: "grant", Version: privacy.Version, Revision: &rev}))
	ctx, err := privacy.Bind(context.Background(), db, uid)
	require.NoError(t, err)
	repo := &fakeRepo{}
	svc, store, _, _ := newTestService(repo)
	svc.WithPrivacy(db)
	var data bytes.Buffer
	require.NoError(t, jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 12, 36)), nil))
	clean := bytes.Clone(data.Bytes())
	data.WriteString("GPS_SYNTHETIC")
	store.objectData = data.Bytes()
	size := int64(data.Len())
	store.head = &ossstore.ObjectMeta{SizeBytes: size, ContentType: "image/jpeg"}
	store.image = &ossstore.ImageInfo{Width: 12, Height: 36, Format: "jpg"}
	req := dto.PresignRequest{Purpose: PurposeFoodImage, Filename: "fixture.jpg", ContentType: "image/jpeg", SizeBytes: size}
	_, err = svc.Presign(ctx, uid, req)
	require.ErrorIs(t, err, privacy.Denied)
	req.Purpose = PurposeLifeImage
	signed, err := svc.Presign(ctx, uid, req)
	require.NoError(t, err)
	_, err = svc.Confirm(ctx, uid+1, signed.FileID, dto.ConfirmRequest{})
	require.Error(t, err)
	result, err := svc.Confirm(ctx, uid, signed.FileID, dto.ConfirmRequest{})
	require.NoError(t, err)
	require.NotNil(t, result.Sticker)
	key := repo.files[signed.FileID].ObjectKey
	require.NotEqual(t, signed.ObjectKey, key)
	require.Contains(t, store.deletedKeys, signed.ObjectKey)
	require.NotEmpty(t, store.puts[key])
	require.False(t, bytes.Contains(store.puts[key], []byte("GPS_SYNTHETIC")))
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(store.puts[key]))
	require.NoError(t, err)
	require.Equal(t, 12, cfg.Width)
	require.Equal(t, 36, cfg.Height)
	_, err = svc.RequireVisionImage(ctx, uid, signed.FileID)
	require.Error(t, err)
	require.Error(t, svc.RequireChatImage(ctx, uid, signed.FileID))
	_, err = canonicalImage(clean, "image/png", 12, 36, 1000)
	require.Error(t, err)
	_, err = canonicalImage(clean, "image/jpeg", 12, 36, 100)
	require.Error(t, err)
	_, err = canonicalImage(append(clean, []byte("Exif\x00\x00")...), "image/jpeg", 12, 36, 1000)
	require.Error(t, err)
}
