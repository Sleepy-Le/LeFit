package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

var ErrInvalidToken = errors.New("invalid recognition token")

type tokenItem struct {
	ItemKey       string   `json:"item_key"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	PortionValue  *float64 `json:"portion_value"`
	PortionUnit   *string  `json:"portion_unit"`
	CaloriesMin   *int     `json:"calories_min"`
	CaloriesMax   *int     `json:"calories_max"`
	ProteinGMin   *float64 `json:"protein_g_min"`
	ProteinGMax   *float64 `json:"protein_g_max"`
	CarbsGMin     *float64 `json:"carbs_g_min"`
	CarbsGMax     *float64 `json:"carbs_g_max"`
	FatGMin       *float64 `json:"fat_g_min"`
	FatGMax       *float64 `json:"fat_g_max"`
	Confidence    *float64 `json:"confidence"`
	Basis         string   `json:"basis"`
	SourceType    string   `json:"source_type"`
	SourceRef     *string  `json:"source_ref"`
	StickerFileID *uint64  `json:"sticker_file_id,omitempty"`
	Corrected     bool     `json:"corrected,omitempty"`
}

type tokenPayload struct {
	Privacy               string      `json:"privacy,omitempty"`
	SessionID             string      `json:"sid"`
	Revision              uint64      `json:"revision"`
	Version               int         `json:"v"`
	UserID                uint64      `json:"user_id"`
	FileID                uint64      `json:"file_id"`
	ExpiresAt             int64       `json:"exp"`
	Items                 []tokenItem `json:"items"`
	Assumptions           []string    `json:"assumptions"`
	Model                 string      `json:"model"`
	NeedsClarification    bool        `json:"needs_clarification,omitempty"`
	ClarificationQuestion *string     `json:"clarification_question,omitempty"`
}

type tokenSigner struct {
	secret []byte
	ttl    time.Duration
}

func newTokenSigner(secret string, ttl time.Duration) *tokenSigner {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &tokenSigner{secret: []byte(secret), ttl: ttl}
}

func (s *tokenSigner) sign(payload tokenPayload) (string, error) {
	payload.Version = 1
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return body + "." + signature, nil
}

func (s *tokenSigner) verify(token string, now time.Time) (*tokenPayload, error) {
	body, signature, ok := splitToken(token)
	if !ok {
		return nil, ErrInvalidToken
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	expected := mac.Sum(nil)
	provided, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(expected, provided) {
		return nil, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return nil, ErrInvalidToken
	}
	var payload tokenPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, ErrInvalidToken
	}
	if payload.Version != 1 || payload.ExpiresAt <= now.Unix() {
		return nil, ErrInvalidToken
	}
	return &payload, nil
}

func splitToken(token string) (string, string, bool) {
	for i := len(token) - 1; i >= 0; i-- {
		if token[i] == '.' {
			if i == 0 || i == len(token)-1 {
				return "", "", false
			}
			return token[:i], token[i+1:], true
		}
	}
	return "", "", false
}
