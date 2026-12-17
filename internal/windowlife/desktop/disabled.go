//go:build !windows || !phase7qa

package desktop

import "errors"

func Open(string) (Host, error) {
	return nil, errors.New("Windows candidate required")
}
