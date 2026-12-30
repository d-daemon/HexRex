//go:build !darwin

package preview

import "errors"

// HexRex previews on macOS only. This keeps the code compiling elsewhere.
func lookup(int) (process, error) { return process{}, errors.ErrUnsupported }
