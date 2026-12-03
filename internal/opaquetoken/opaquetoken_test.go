package opaquetoken

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"
)

func TestANewTokenCarriesItsPrefixAndIsStoredOnlyAsItsSHA256(t *testing.T) {
	t.Parallel()
	plain, hash, err := New("sot_")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plain, "sot_") || len(plain) != len("sot_")+43 {
		t.Fatalf("token %q has the wrong shape", plain)
	}
	sum := sha256.Sum256([]byte(plain))
	if !bytes.Equal(hash, sum[:]) || !bytes.Equal(Hash(plain), sum[:]) {
		t.Fatalf("hash is not the SHA-256 of the plaintext")
	}
	other, _, err := New("sot_")
	if err != nil || other == plain {
		t.Fatalf("two tokens are equal or failed: %v", err)
	}
	if !Shaped(plain, "sot_") {
		t.Errorf("Shaped refused a fresh token")
	}
}

func TestShapedRefusesAWrongPrefixOrLength(t *testing.T) {
	t.Parallel()
	plain, _, err := New("so_")
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{plain[:len(plain)-1], plain + "x", "xx_" + plain[3:], ""} {
		if Shaped(tok, "so_") {
			t.Errorf("Shaped(%q) = true", tok)
		}
	}
}
