package a2a

import (
	"crypto/subtle"
	"encoding/json"
	"strings"
	"time"

	wire "github.com/a2aproject/a2a-go/v2/a2a"
)

const bearerPrefix = "bearer "

func VerifyPush(authorization, token string) bool {
	if token == "" || len(authorization) < len(bearerPrefix) || !strings.EqualFold(authorization[:len(bearerPrefix)], bearerPrefix) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(authorization[len(bearerPrefix):]), []byte(token)) == 1
}

func ReadPush(body []byte) (Event, error) {
	var resp wire.StreamResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Event{}, ErrInvalidPush
	}
	ev := eventOf(resp.Event)
	if ev.TaskID == "" {
		return Event{}, ErrInvalidPush
	}
	return ev, nil
}

func (e Event) Key() string {
	at := ""
	if !e.At.IsZero() {
		at = e.At.UTC().Format(time.RFC3339Nano)
	}
	return strings.Join([]string{e.TaskID, string(e.State), at, e.ArtifactID}, "\x00")
}
