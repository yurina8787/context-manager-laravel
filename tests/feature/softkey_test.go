package feature_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
)

const (
	testRPID   = "localhost"
	testOrigin = "http://localhost:8000"
)

// softKey is a minimal software authenticator (ES256, "none" attestation) for feature tests.
type softKey struct {
	priv       *ecdsa.PrivateKey
	credID     []byte
	userHandle []byte
	counter    uint32
	alwaysZero bool // synced passkeys on some platforms never count
}

func newSoftKey(t testing.TB) *softKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)

	return &softKey{priv: priv, credID: id}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64(t testing.TB, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func clientData(typ, challenge string) []byte {
	raw, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": testOrigin, "crossOrigin": false})

	return raw
}

func (k *softKey) authData(flags byte, attested bool) []byte {
	rp := sha256.Sum256([]byte(testRPID))
	out := append([]byte{}, rp[:]...)
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, k.counter)
	if attested {
		out = append(out, make([]byte, 16)...)
		out = binary.BigEndian.AppendUint16(out, uint16(len(k.credID)))
		out = append(out, k.credID...)
		pubBytes, err := k.priv.PublicKey.Bytes()
		if err != nil {
			panic(err)
		}
		x, y := pubBytes[1:33], pubBytes[33:65]
		cose, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: x, -3: y})
		out = append(out, cose...)
	}

	return out
}

// create answers a registration challenge (the JSON of publicKey.challenge) with a credential in toJSON() shape.
func (k *softKey) create(t testing.TB, options map[string]any) map[string]any {
	t.Helper()
	pk := options["publicKey"].(map[string]any)
	k.userHandle = unb64(t, pk["user"].(map[string]any)["id"].(string))
	cd := clientData("webauthn.create", pk["challenge"].(string))
	att, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": k.authData(0x01|0x04|0x40, true)})

	return map[string]any{
		"id": b64(k.credID), "rawId": b64(k.credID), "type": "public-key",
		"response":                map[string]any{"clientDataJSON": b64(cd), "attestationObject": b64(att), "transports": []string{"internal"}},
		"clientExtensionResults":  map[string]any{},
		"authenticatorAttachment": "platform",
	}
}

// get answers a login challenge, incrementing the counter first like a real authenticator.
func (k *softKey) get(t testing.TB, options map[string]any) map[string]any {
	t.Helper()
	pk := options["publicKey"].(map[string]any)
	if !k.alwaysZero {
		k.counter++
	}
	cd := clientData("webauthn.get", pk["challenge"].(string))
	ad := k.authData(0x01|0x04, false)
	cdHash := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad...), cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	return map[string]any{
		"id": b64(k.credID), "rawId": b64(k.credID), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON": b64(cd), "authenticatorData": b64(ad), "signature": b64(sig), "userHandle": b64(k.userHandle),
		},
		"clientExtensionResults": map[string]any{},
	}
}
