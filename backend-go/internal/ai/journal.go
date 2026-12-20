package ai

import "context"

// The journal model never needs user identities, file references or body text.
type JournalFacts struct {
	FoodRecords int    `json:"food_records"`
	Photos      int    `json:"photos"`
	Note        string `json:"note"`
}

type JournalDraft struct {
	Draft string `json:"draft"`
}

func (c *Client) PolishJournal(ctx context.Context, rid string, facts JournalFacts) (string, error) {
	var out JournalDraft
	err := c.postJSON(ctx, "/internal/v1/journal/polish", rid, facts, &out)
	return out.Draft, err
}
