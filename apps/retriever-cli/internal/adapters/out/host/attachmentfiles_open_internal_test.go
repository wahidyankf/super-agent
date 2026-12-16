package host

import "testing"

// TestOpenReadReportsAMissingFile checks that the real open of an upload file returns the error of a missing file, so the
// use case reports it as an unavailable file.
func TestOpenReadReportsAMissingFile(t *testing.T) {
	t.Parallel()
	if file, err := openRead("no-such-folder/no-such-file.bin"); err == nil || file != nil {
		t.Fatalf("openRead = %v, %v; want no file and an error", file, err)
	}
}
