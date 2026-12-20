package dto

import (
	"bytes"
	"encoding/json"
)

// Only resource locators are accepted from browsers, never resolved facts.
func (r *Resource) UnmarshalJSON(data []byte) error {
	type wire Resource
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode((*wire)(r))
}

type Resource struct {
	Kind    string `json:"kind"`
	ID      uint64 `json:"id"`
	Version uint64 `json:"version,omitempty"`
	Key     string `json:"key,omitempty"`
}

type SendMessageRequest struct {
	Resource    *Resource `json:"resource,omitempty"`
	MessageID   string    `json:"message_id" validate:"required,uuid"`
	Content     string    `json:"content" validate:"omitempty,max=8000"`
	EquipmentID *uint64   `json:"equipment_id" validate:"omitempty,gt=0"`
	ImageFileID *uint64   `json:"image_file_id" validate:"omitempty,gt=0"`
}
