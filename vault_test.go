package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestKDFVector(t *testing.T) {
	want := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if got := hex.EncodeToString(derive([]byte("password"), []byte("salt"), 1)); got != want {
		t.Fatal(got)
	}
}

func TestVaultBinding(t *testing.T) {
	p := sample()
	pw := []byte("a long test passphrase")
	key := []byte("test-secret-only")
	r, e := seal(p, pw, key)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(r)
	if bytes.Contains(b, key) {
		t.Fatal("plaintext persisted")
	}
	got, e := unseal(p, pw, r)
	if e != nil || !bytes.Equal(got, key) {
		t.Fatal("round trip failed")
	}
	q := p
	q.Endpoint = "https://other.example.com"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("endpoint substitution allowed")
	}
	q = p
	q.Plan = "coding"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("plan substitution allowed")
	}
	q = p
	q.ID = "other"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("ID substitution allowed")
	}
	q = p
	q.Auth = "api-key"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("auth substitution allowed")
	}
	if _, e = unseal(p, []byte("incorrect passphrase"), r); e == nil {
		t.Fatal("wrong password accepted")
	}
	r.Ciphertext[0] ^= 1
	if _, e = unseal(p, pw, r); e == nil {
		t.Fatal("tampering accepted")
	}
	r.Rounds = 999999999
	if _, e = unseal(p, pw, r); e == nil {
		t.Fatal("invalid work factor accepted")
	}
}

func TestFreshSaltAndNonce(t *testing.T) {
	p := sample()
	pw := []byte("test passphrase 123")
	a, e := seal(p, pw, []byte("key"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := seal(p, pw, []byte("key"))
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(a.Salt, b.Salt) || bytes.Equal(a.Nonce, b.Nonce) || bytes.Equal(a.Ciphertext, b.Ciphertext) {
		t.Fatal("reused random values")
	}
}

func TestArgon2IndependentVector(t *testing.T) {
	got := argon2.IDKey([]byte("test-password"), []byte("0123456789abcdef"), 3, 65536, 4, 32)
	if hex.EncodeToString(got) != "d774d399883c545c11b8dc7253c37ce196dca2c3234964b8dc91f39ef894871c" {
		t.Fatal("Argon2id independent vector mismatch")
	}
}

func TestVaultVersionUpgrade(t *testing.T) {
	p := sample()
	pw := []byte("synthetic-password")
	key := []byte("synthetic-api-key")
	r := Record{Version: 1, KDF: "pbkdf2-hmac-sha256", Rounds: rounds, Salt: bytes.Repeat([]byte{1}, 16), Nonce: bytes.Repeat([]byte{2}, 12)}
	b, _ := aes.NewCipher(derive(pw, r.Salt, rounds))
	g, _ := cipher.NewGCM(b)
	r.Ciphertext = g.Seal(nil, r.Nonce, key, bindingVersion(p, 1))
	plain, e := unseal(p, pw, r)
	if e != nil || !bytes.Equal(plain, key) {
		t.Fatal(e)
	}
	next, e := seal(p, pw, plain)
	if e != nil || next.Version != 2 || next.MemoryKiB != 65536 || next.Parallelism != 4 {
		t.Fatal(e, next)
	}
	plain, e = unseal(p, pw, next)
	if e != nil || !bytes.Equal(plain, key) {
		t.Fatal(e)
	}
	next.MemoryKiB = 1 << 31
	if _, e = unseal(p, pw, next); e == nil {
		t.Fatal("unbounded KDF accepted")
	}
}
