package catalog

import (
	"context"
	"encoding/json"
)

func (s *Service) CardByKey(ctx context.Context, key string) (Card, bool, error) {
	hits, err := s.repo.DocsByKeys(ctx, []string{key})
	if err != nil {
		return Card{}, false, err
	}
	hit, ok := hits[key]
	if !ok {
		return Card{}, false, nil
	}

	var card Card
	if err := json.Unmarshal(hit.Payload, &card); err != nil {
		return Card{}, false, err
	}
	return NormalizeCard(card), true, nil
}
