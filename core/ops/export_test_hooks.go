package ops

// SetTrashForTest replaces the move-to-trash step and returns a function that
// restores the original. For tests only (it lets other packages exercise
// delete-with-data without touching the real Trash).
func SetTrashForTest(f func(string) error) (restore func()) {
	old := moveToTrash
	moveToTrash = f
	return func() { moveToTrash = old }
}
