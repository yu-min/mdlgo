package main

import (
	"fmt"
	"os"
)

func (a App) upgradeKey(p Profile) error {
	var r Record
	if err := readJSON(a.keyPath(p.ID), &r); err != nil {
		return err
	}
	if r.Version == 2 {
		fmt.Println("Vault record already uses Argon2id")
		return nil
	}
	if err := confirmTTY("Upgrade encrypted credential to Argon2id? Type yes: "); err != nil {
		return err
	}
	pw, err := secretPrompt("Vault passphrase: ")
	if err != nil {
		return err
	}
	defer clear(pw)
	key, err := unseal(p, pw, r)
	if err != nil {
		return err
	}
	defer clear(key)
	next, err := seal(p, pw, key)
	if err != nil {
		return err
	}
	if err = writeJSON(a.keyPath(p.ID), next); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "Credential upgraded to Argon2id; endpoint binding preserved")
	return nil
}
