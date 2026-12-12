//go:build !darwin && !linux && !windows

package trash

func MoveToTrash(path string) error { return ErrUnsupported }
