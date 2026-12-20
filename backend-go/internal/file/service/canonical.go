package service

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"lefit/backend/internal/common/apperr"
)

// Clients must rotate before upload. Reject unsanitized EXIF instead of silently losing orientation.
func canonicalImage(raw []byte, mime string, w, h, limit int) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !formatMatches(mime, format) || cfg.Width != w || cfg.Height != h || h <= 0 || w <= 0 || w > limit/h ||
		(format == "jpeg" && bytes.Contains(raw, []byte("Exif\x00\x00"))) || (format == "png" && bytes.Contains(raw, []byte("eXIf"))) {
		return nil, apperr.ErrFileUploadInvalid
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 92})
	} else {
		err = png.Encode(&out, img)
	}
	return out.Bytes(), err
}
