//go:build !unix

package thunderbird

import "errors"

func lock(string) (func() error, error) {
	return nil, errors.New("changing the Thunderbird settings works on macOS and Linux only")
}
