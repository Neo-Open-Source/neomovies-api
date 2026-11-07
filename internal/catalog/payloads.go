package catalog

import "openruntimes/handler/internal/platform/jsonx"

type payloadList struct {
	order []string
	byKey map[string]*Payload
}

func newPayloadList() *payloadList {
	return &payloadList{byKey: map[string]*Payload{}}
}

func (l *payloadList) add(payload *Payload, kind *Kind) {
	if kind != nil && payload.Kind != *kind {
		return
	}

	key := dedupeKey(payload)
	if _, exists := l.byKey[key]; exists {
		return
	}
	l.byKey[key] = payload
	l.order = append(l.order, key)
}

func (l *payloadList) list() []*Payload {
	payloads := make([]*Payload, 0, len(l.order))
	for _, key := range l.order {
		payloads = append(payloads, l.byKey[key])
	}
	return payloads
}

func (l *payloadList) len() int {
	return len(l.order)
}

type payloadGroups struct {
	order []string
	byKey map[string][]*Payload
}

func newPayloadGroups() *payloadGroups {
	return &payloadGroups{byKey: map[string][]*Payload{}}
}

func (g *payloadGroups) add(payload *Payload) {
	key := identityKey(payload)
	if _, exists := g.byKey[key]; !exists {
		g.order = append(g.order, key)
	}
	g.byKey[key] = append(g.byKey[key], payload)
}

func (g *payloadGroups) list() [][]*Payload {
	groups := make([][]*Payload, 0, len(g.order))
	for _, key := range g.order {
		groups = append(groups, g.byKey[key])
	}
	return groups
}

func identityKey(payload *Payload) string {
	kp, _, shikimori, imdb := payload.IDs()
	switch {
	case payload.Provider == "kodik" && positive(shikimori):
		return "shikimori:" + jsonx.Format(*shikimori)
	case positive(kp):
		return "kp:" + jsonx.Format(*kp)
	case imdb != nil && *imdb != "":
		return "imdb:" + *imdb
	}
	return payload.Key
}

func dedupeKey(payload *Payload) string {
	key := identityKey(payload)
	if key != payload.Key {
		return key
	}
	if _, tmdb, _, _ := payload.IDs(); payload.Provider == "alloha" && positive(tmdb) {
		return "tmdb:" + jsonx.Format(*tmdb)
	}
	return payload.Key
}

func cardsFromPayloads(payloads []*Payload) []Card {
	now := NowISO()
	cards := make([]Card, 0, len(payloads))
	for _, payload := range payloads {
		card := ToCard(MergeProvider(nil, *payload, now))
		card.Available = true
		cards = append(cards, card)
	}
	return cards
}
