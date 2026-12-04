package sealed

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func id(b byte) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{b}, Valid: true}
}

func TestASealedValueOpensOnlyWithTheSameKeyPurposeAndRow(t *testing.T) {
	t.Parallel()
	key := Key("0123456789abcdef0123456789abcdef")
	sealed, err := key.Seal("datasource", id(1), []byte("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("hunter2")) {
		t.Fatalf("sealed value holds the plaintext")
	}
	plain, err := key.Open("datasource", id(1), sealed)
	if err != nil || string(plain) != "hunter2" {
		t.Fatalf("Open = %q, %v", plain, err)
	}
	again, err := key.Seal("datasource", id(1), []byte("hunter2"))
	if err != nil || bytes.Equal(again, sealed) {
		t.Fatalf("two seals are equal: %v", err)
	}
	cases := []struct {
		name    string
		key     Key
		purpose string
		row     pgtype.UUID
		sealed  []byte
	}{
		{"another key", Key("another key entirely"), "datasource", id(1), sealed},
		{"another purpose", key, "webhook", id(1), sealed},
		{"another row", key, "datasource", id(2), sealed},
		{"tampered", key, "datasource", id(1), append(bytes.Clone(sealed[:len(sealed)-1]), sealed[len(sealed)-1]^1)},
		{"shorter than a nonce", key, "datasource", id(1), sealed[:4]},
	}
	for _, c := range cases {
		if _, err := c.key.Open(c.purpose, c.row, c.sealed); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: err = %v, want ErrUnreadable", c.name, err)
		}
	}
}

func TestAnUnsetKeyNeitherSealsNorOpens(t *testing.T) {
	t.Parallel()
	var key Key
	if key.Set() || !Key("k").Set() {
		t.Fatalf("Set is wrong")
	}
	if _, err := key.Seal("p", id(1), []byte("x")); !errors.Is(err, ErrNoKey) {
		t.Errorf("Seal err = %v", err)
	}
	if _, err := key.Open("p", id(1), []byte("x")); !errors.Is(err, ErrNoKey) {
		t.Errorf("Open err = %v", err)
	}
}
