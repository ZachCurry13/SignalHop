package main

import (
	"io"
	"os"
)

// moveFile renames src to dst. When the library folder is on another disk or mount
// than the working folder, a rename fails ("invalid cross-device link"), so the file
// is copied beside its final name first and swapped in, so a half copy never shows up.
func moveFile(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	in, oerr := os.Open(src)
	if oerr != nil {
		return err
	}
	defer in.Close()
	part := dst + ".part"
	out, cerr := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if cerr != nil {
		return cerr // the real reason: no permission, no space, a read-only folder
	}
	if _, cerr = io.Copy(out, in); cerr == nil {
		cerr = out.Close()
	} else {
		out.Close()
	}
	if cerr == nil {
		cerr = os.Rename(part, dst)
	}
	if cerr != nil {
		os.Remove(part)
		return cerr
	}
	return os.Remove(src)
}
