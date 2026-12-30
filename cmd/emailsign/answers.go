package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/caffe-doppio/emailsign/internal/signature"
)

// answers is what the wizard was told for one job, in the form it accepts back.
type answers struct {
	Job   string `json:"job"`
	Scope string `json:"scope"`
	Stack string `json:"stack"`
}

// history holds one entry per job, the latest first.
type history []answers

func readHistory(path string) (history, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var h history
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&h); err != nil {
		return nil, fmt.Errorf("%s: %w\nfix it, or delete it to start afresh", path, err)
	}
	return h, nil
}

func (h history) write(path string) error {
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// suggest returns the answers for this job, or else the latest ones.
func (h history) suggest(job string) answers {
	if i := slices.IndexFunc(h, func(a answers) bool { return strings.EqualFold(a.Job, job) }); i >= 0 {
		return h[i]
	}
	if len(h) > 0 {
		return h[0]
	}
	return answers{}
}

// with puts the answers of card first, in place of older ones for the same job.
func (h history) with(card signature.Card) history {
	latest := answers{card.Job, strings.Join(card.Scope, ", "), card.StackLabel()}
	older := slices.DeleteFunc(slices.Clone(h), func(a answers) bool { return strings.EqualFold(a.Job, card.Job) })
	return append(history{latest}, older...)
}
