package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// A single atomic state preserves the high-water mark during explicit rollback.
// Archived packages are display metadata only and are reverified on every load.
type metadataVersions struct {
	Highest int              `json:"highest"`
	Active  int              `json:"active"`
	Packs   []signedMetadata `json:"packs"`
}

func metadataVersionsPath(a App) string {
	return filepath.Join(a.Root, "model-metadata-versions.json")
}

func validateMetadataVersions(v metadataVersions) (signedMetadata, metadataPack, error) {
	var active signedMetadata
	var selected metadataPack
	if len(v.Packs) == 0 || len(v.Packs) > 3 || v.Highest <= catalogSequence || v.Active <= catalogSequence {
		return active, selected, errors.New("invalid metadata version state")
	}
	last := catalogSequence
	signer := keyFingerprint(v.Packs[0].PublicKey)
	for _, s := range v.Packs {
		p, err := verifyMetadata(s)
		if err != nil || p.Sequence <= last || keyFingerprint(s.PublicKey) != signer {
			return active, selected, errors.New("invalid archived metadata")
		}
		last = p.Sequence
		if p.Sequence == v.Active {
			active, selected = s, p
		}
	}
	if last != v.Highest || selected.Sequence != v.Active {
		return active, selected, errors.New("metadata version state inconsistent")
	}
	return active, selected, nil
}

func readMetadataVersions(a App) (metadataVersions, error) {
	var v metadataVersions
	if err := readJSON(metadataVersionsPath(a), &v); err != nil {
		if !os.IsNotExist(err) {
			return v, err
		}
		// Migrate the legacy single-package representation on the first write.
		var old signedMetadata
		if err := readJSON(metadataPath(a), &old); err != nil {
			return v, err
		}
		p, err := verifyMetadata(old)
		if err != nil {
			return v, err
		}
		v = metadataVersions{Highest: p.Sequence, Active: p.Sequence, Packs: []signedMetadata{old}}
	}
	_, _, err := validateMetadataVersions(v)
	return v, err
}

func advanceMetadataVersions(v metadataVersions, s signedMetadata) (metadataVersions, error) {
	p, err := verifyMetadata(s)
	if err != nil {
		return v, err
	}
	if len(v.Packs) > 0 {
		if _, _, err := validateMetadataVersions(v); err != nil {
			return v, err
		}
		if keyFingerprint(v.Packs[0].PublicKey) != keyFingerprint(s.PublicKey) {
			return v, errors.New("signer change refused")
		}
	}
	if p.Sequence <= catalogSequence || p.Sequence <= v.Highest {
		return v, errors.New("sequence rollback refused")
	}
	next := metadataVersions{Highest: p.Sequence, Active: p.Sequence, Packs: append(append([]signedMetadata(nil), v.Packs...), s)}
	if len(next.Packs) > 3 {
		next.Packs = next.Packs[len(next.Packs)-3:]
	}
	// Keep the serialized archive within the same bound as readPrivate.
	// Retain the highest accepted package even if older packages must be evicted.
	for {
		b, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return v, err
		}
		if len(b)+1 <= maxFile {
			break
		}
		if len(next.Packs) <= 1 {
			return v, errors.New("metadata archive exceeds file size limit")
		}
		next.Packs = next.Packs[1:]
	}
	_, _, err = validateMetadataVersions(next)
	return next, err
}

func selectMetadataVersion(v metadataVersions, sequence int) (metadataVersions, error) {
	if _, _, err := validateMetadataVersions(v); err != nil {
		return v, err
	}
	next := v
	next.Active = sequence
	if _, _, err := validateMetadataVersions(next); err != nil {
		return v, err
	}
	return next, nil
}

func metadataVersionCommand(a App, args []string) error {
	if len(args) == 0 || (args[0] != "history" && args[0] != "rollback") {
		return errors.New("expected metadata history or rollback")
	}
	v, err := readMetadataVersions(a)
	if err != nil {
		if os.IsNotExist(err) && args[0] == "history" && len(args) == 1 {
			fmt.Println("Embedded metadata only")
			return nil
		}
		return err
	}
	if args[0] == "history" && len(args) == 1 {
		fmt.Printf("Active sequence: %d; highest accepted sequence: %d\n", v.Active, v.Highest)
		for _, s := range v.Packs {
			p, err := verifyMetadata(s)
			if err != nil {
				return err
			}
			fmt.Printf("sequence %d; signer %s\n", p.Sequence, keyFingerprint(s.PublicKey))
		}
		return nil
	}
	if args[0] != "rollback" || len(args) != 2 {
		return errors.New("usage: mdlgo models catalog rollback SEQUENCE")
	}
	sequence, err := strconv.Atoi(args[1])
	if err != nil {
		return errors.New("invalid metadata sequence")
	}
	next, err := selectMetadataVersion(v, sequence)
	if err != nil {
		return err
	}
	if err := confirmTTY("Switch to archived signed display metadata? Type yes: "); err != nil {
		return err
	}
	return writeJSON(metadataVersionsPath(a), next)
}
