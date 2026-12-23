package main

import (
	"io"
	"log"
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
	_, cerr = io.Copy(out, in)
	if cerr == nil {
		cerr = out.Sync() // on the disk before the original goes
	}
	if e := out.Close(); cerr == nil {
		cerr = e
	}
	if cerr == nil {
		cerr = os.Rename(part, dst)
	}
	if cerr != nil {
		os.Remove(part)
		return cerr
	}
	if err := os.Remove(src); err != nil {
		log.Printf("a copy was left behind: %v", err) // the file itself is saved
	}
	return nil
}
