package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"lefit/backend/internal/platform/ossstore"
)

type fileRow struct {
	ID          uint64    `gorm:"column:id"`
	OwnerUserID uint64    `gorm:"column:owner_user_id"`
	ObjectKey   string    `gorm:"column:object_key"`
	MimeType    string    `gorm:"column:mime_type"`
	SizeBytes   int64     `gorm:"column:size_bytes"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func main() {
	dir := flag.String("dir", envOr("LEFIT_STORAGE_DIR", "uploads"), "local uploads directory")
	flag.Parse()

	ctx := context.Background()
	dsn := mustEnv("LEFIT_DATABASE_DSN")
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		fmt.Println("open mysql: error")
		os.Exit(1)
	}
	store, err := ossstore.New(ossstore.Options{
		Endpoint:        mustEnv("LEFIT_OSS_ENDPOINT"),
		PublicEndpoint:  os.Getenv("LEFIT_OSS_PUBLIC_ENDPOINT"),
		Region:          mustEnv("LEFIT_OSS_REGION"),
		Bucket:          mustEnv("LEFIT_OSS_BUCKET"),
		STSRoleARN:      mustEnv("LEFIT_OSS_STS_ROLE_ARN"),
		STSEndpoint:     os.Getenv("LEFIT_OSS_STS_ENDPOINT"),
		AccessKeyID:     mustEnv("LEFIT_OSS_ACCESS_KEY_ID"),
		AccessKeySecret: mustEnv("LEFIT_OSS_ACCESS_KEY_SECRET"),
		PresignTTL:      15 * time.Minute,
	})
	if err != nil {
		fmt.Println("open oss: error")
		os.Exit(1)
	}

	var rows []fileRow
	if err := db.WithContext(ctx).
		Table("files").
		Select("id, owner_user_id, object_key, mime_type, size_bytes, created_at").
		Where("deleted_at IS NULL").
		Scan(&rows).Error; err != nil {
		fmt.Println("query files: error")
		os.Exit(1)
	}
	byKey := make(map[string]fileRow, len(rows))
	for _, row := range rows {
		byKey[row.ObjectKey] = row
	}

	envName := strings.TrimSpace(envOr("LEFIT_SERVER_ENV", "dev"))
	total, success, failed, skipped := 0, 0, 0, 0
	localPaths := make(map[string]struct{})
	walkErr := filepath.WalkDir(*dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			failed++
			fmt.Println("id=0 failed reason=walk")
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(*dir, path)
		if err != nil {
			failed++
			fmt.Println("id=0 failed reason=relative_path")
			return nil
		}
		relative = filepath.ToSlash(relative)
		localPaths[relative] = struct{}{}
		row, ok := byKey[relative]
		if !ok {
			skipped++
			return nil
		}
		total++

		data, err := os.ReadFile(path)
		if err != nil {
			failed++
			fmt.Printf("id=%d failed reason=read_local\n", row.ID)
			return nil
		}
		targetKey := fmt.Sprintf("%s/%d/legacy/%s", envName, row.OwnerUserID, relative)
		exists, err := store.ObjectExists(ctx, targetKey)
		if err != nil {
			failed++
			fmt.Printf("id=%d failed reason=oss_exists\n", row.ID)
			return nil
		}
		if !exists {
			contentType := strings.TrimSpace(row.MimeType)
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			if err := store.PutObject(
				ctx,
				targetKey,
				bytes.NewReader(data),
				int64(len(data)),
				contentType,
			); err != nil {
				failed++
				fmt.Printf("id=%d failed reason=oss_put\n", row.ID)
				return nil
			}
		}
		result := db.WithContext(ctx).Exec(
			"UPDATE files SET object_key = ?, status = 'ready', size_bytes = ?, error_key = '' "+
				"WHERE id = ? AND object_key = ? AND deleted_at IS NULL",
			targetKey,
			len(data),
			row.ID,
			relative,
		)
		if result.Error != nil || result.RowsAffected == 0 {
			failed++
			fmt.Printf("id=%d failed reason=db_update\n", row.ID)
			return nil
		}
		sum := sha256.Sum256(data)
		success++
		fmt.Printf("id=%d ok sha256=%s\n", row.ID, hex.EncodeToString(sum[:])[:12])
		return nil
	})
	if walkErr != nil {
		fmt.Println("walk local directory: error")
	}
	if _, err := os.Stat(*dir); errors.Is(err, os.ErrNotExist) {
		fmt.Println("local directory: not found")
	}

	missingLocal := 0
	for _, row := range rows {
		if strings.HasPrefix(row.ObjectKey, envName+"/") {
			continue
		}
		if _, ok := localPaths[row.ObjectKey]; ok {
			continue
		}
		missingLocal++
	}
	fmt.Printf("summary total=%d success=%d failed=%d skipped=%d db_rows_missing_local=%d\n",
		total, success, failed, skipped, missingLocal)
	fmt.Println("original files retained; delete manually after 7 days")
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func mustEnv(name string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		fmt.Println(name + " is required")
		os.Exit(1)
	}
	return value
}
