package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"testing"
)

func testArchivedMetadata(t *testing.T, key ed25519.PrivateKey, sequence int) signedMetadata {
	t.Helper()
	var model catalogModel
	for _, m := range modelCatalogRegistry()["glm-cn"].Models {
		model = m
		break
	}
	model.SourceURL = "https://example.invalid/model"
	model.Checked = "2026-12-14"
	p := metadataPack{Schema: 1, Sequence: sequence, Models: map[string][]catalogModel{"glm-cn": {model}}}
	payload, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return signedMetadata{Payload: payload, Signature: ed25519.Sign(key, append([]byte(catalogDomain), payload...)), PublicKey: key.Public().(ed25519.PublicKey)}
}

func TestMetadataVersionRollbackReplay(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var v metadataVersions
	for i := 2; i <= 5; i++ {
		v, err = advanceMetadataVersions(v, testArchivedMetadata(t, key, i))
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(v.Packs) != 3 || v.Highest != 5 || v.Active != 5 {
		t.Fatal("incorrect archive retention")
	}
	v, err = selectMetadataVersion(v, 3)
	if err != nil || v.Active != 3 || v.Highest != 5 {
		t.Fatal("rollback changed high-water mark")
	}
	if _, err := advanceMetadataVersions(v, testArchivedMetadata(t, key, 4)); err == nil {
		t.Fatal("replayed update accepted")
	}
	if _, err := selectMetadataVersion(v, 2); err == nil {
		t.Fatal("evicted version selected")
	}
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := advanceMetadataVersions(v, testArchivedMetadata(t, other, 6)); err == nil {
		t.Fatal("signer change accepted")
	}
	next, err := advanceMetadataVersions(v, testArchivedMetadata(t, key, 6))
	if err != nil || next.Active != 6 || next.Highest != 6 {
		t.Fatal("valid update after rollback failed")
	}
}

func TestMetadataArchivePersistenceAndTampering(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := App{Root: t.TempDir()}
	s := testArchivedMetadata(t, key, 2)
	if err := writeJSON(metadataPath(a), s); err != nil {
		t.Fatal(err)
	}
	v, err := readMetadataVersions(a)
	if err != nil || v.Highest != 2 {
		t.Fatal("legacy metadata migration failed", err)
	}
	v, err = advanceMetadataVersions(v, testArchivedMetadata(t, key, 3))
	if err != nil {
		t.Fatal(err)
	}
	v, err = selectMetadataVersion(v, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(metadataVersionsPath(a), v); err != nil {
		t.Fatal(err)
	}
	_, active, err := loadMetadata(a)
	if err != nil || active.Sequence != 2 {
		t.Fatal("active version not persisted", err)
	}
	v.Highest = 2
	if _, _, err := validateMetadataVersions(v); err == nil {
		t.Fatal("inconsistent high-water mark accepted")
	}
	v.Highest = 3
	v.Packs[1].Signature[0] ^= 1
	if _, _, err := validateMetadataVersions(v); err == nil {
		t.Fatal("tampered inactive package accepted")
	}
}

func TestMetadataArchiveCapacity(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var v metadataVersions
	for seq := 2; seq <= 4; seq++ {
		pack := testArchivedMetadata(t, key, seq)
		for len(pack.Payload) < 1<<20 {
			pack.Payload = append(pack.Payload, ' ')
		}
		pack.Signature = ed25519.Sign(key, append([]byte(catalogDomain), pack.Payload...))
		v, err = advanceMetadataVersions(v, pack)
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(v.Packs) != 2 || v.Highest != 4 || v.Active != 4 {
		t.Fatal("archive must evict oldest oversized history")
	}
	a := App{Root: t.TempDir()}
	if err := writeJSON(metadataVersionsPath(a), v); err != nil {
		t.Fatal(err)
	}
	got, err := readMetadataVersions(a)
	if err != nil || got.Highest != 4 {
		t.Fatal("bounded archive cannot be reloaded", err)
	}
}
