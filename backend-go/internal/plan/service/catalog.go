package service

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"lefit/backend/internal/equipment/model"
)

type Catalog interface {
	Exercises(context.Context, bool) ([]model.Exercise, error)
}

func (s *Service) WithCatalog(c Catalog) *Service { s.catalog = c; return s }

// Match only exact names first, then unique aliases. Never replace a name snapshot.
func match(items []model.Exercise, name string, id uint64, creating bool) uint64 {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}
	var names, aliases []uint64
	for _, x := range items {
		if id != 0 && x.ID != id {
			continue
		}
		if id != 0 && !creating {
			return id
		}
		if strings.EqualFold(name, x.Name) {
			names = append(names, x.ID)
		} else if slices.ContainsFunc(x.Aliases, func(a string) bool { return strings.EqualFold(strings.TrimSpace(a), name) }) {
			aliases = append(aliases, x.ID)
		}
	}
	if len(names) == 1 {
		return names[0]
	}
	if len(names) == 0 && len(aliases) == 1 {
		return aliases[0]
	}
	return 0
}

func (s *Service) resolve(ctx context.Context, raw []byte, creating bool) []byte {
	if s.catalog == nil {
		return raw
	}
	items, err := s.catalog.Exercises(ctx, true)
	if err != nil {
		items = nil
	}
	// Keep unknown fields and integer precision across schema versions.
	var plan map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&plan) != nil {
		return raw
	}
	days, _ := plan["days"].([]any)
	for _, day := range days {
		d, _ := day.(map[string]any)
		exercises, _ := d["exercises"].([]any)
		for _, exercise := range exercises {
			x, _ := exercise.(map[string]any)
			name, _ := x["name"].(string)
			value := x["exercise_id"]
			delete(x, "exercise_id")
			var id uint64
			if value != nil {
				number, _ := value.(json.Number)
				id, err = strconv.ParseUint(string(number), 10, 64)
				if err != nil || id == 0 {
					continue
				}
			}
			if resolved := match(items, name, id, creating); resolved != 0 {
				x["exercise_id"] = resolved
			}
		}
	}
	result, err := json.Marshal(plan)
	if err != nil {
		return raw
	}
	return result
}
