//go:build !darwin && !linux && !(windows && (amd64 || arm64))

package trash

func MoveToTrash(path string) error { return ErrUnsupported }
