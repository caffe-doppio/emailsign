package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/caffe-doppio/emailsign/internal/thunderbird"
)

// installLocally copies the signature into the Thunderbird profile, then offers
// it to each identity that does not use it yet.
func installLocally(w wizard, profile thunderbird.Profile, name string, html []byte) error {
	path, err := profile.Copy(name, html)
	if err != nil {
		return err
	}
	w.done("your signature is in the Thunderbird profile", path)
	identities, err := profile.Identities(name)
	if err != nil {
		return err
	}
	var ids, emails []string
	for _, identity := range identities {
		if identity.Installed {
			fmt.Fprintln(w.out, "Thunderbird already uses it for", identity.Email)
			continue
		}
		question := "Use it in Thunderbird for " + identity.Email
		if identity.File != "" {
			question += ", in place of " + identity.File
		}
		accepted, err := w.confirm(question + "?")
		if err != nil {
			return err
		}
		if accepted {
			ids, emails = append(ids, identity.ID), append(emails, identity.Email)
		}
	}
	if ids == nil {
		return nil
	}
	for {
		err := profile.Use(name, ids)
		if err == nil {
			break
		}
		if !errors.Is(err, thunderbird.ErrOpen) {
			return err
		}
		retry, err := w.confirm("Thunderbird is open and would undo the change. Quit it, then answer y. Continue?")
		if err != nil {
			return err
		}
		if !retry {
			fmt.Fprintln(w.out, "Thunderbird settings not changed")
			return nil
		}
	}
	w.done("Thunderbird now uses it for", strings.Join(emails, ", "))
	return nil
}
