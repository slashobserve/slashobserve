package a2a

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"strings"

	wire "github.com/a2aproject/a2a-go/v2/a2a"
)

const bearerPrefix = "bearer "

func VerifyPush(authorization, token string) bool {
	if token == "" || len(authorization) < len(bearerPrefix) || !strings.EqualFold(authorization[:len(bearerPrefix)], bearerPrefix) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(authorization[len(bearerPrefix):]), []byte(token)) == 1
}

type Delivery struct {
	Event Event
	Key   string
}

func ReadPush(body []byte) (Delivery, error) {
	var resp wire.StreamResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Delivery{}, ErrInvalidPush
	}
	ev := eventOf(resp.Event)
	if ev.TaskID == "" {
		return Delivery{}, ErrInvalidPush
	}
	sum := sha256.Sum256(body)
	return Delivery{Event: ev, Key: ev.TaskID + "\x00" + hex.EncodeToString(sum[:])}, nil
}
