package main

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"
	"syscall"
)

func (p Settings) mediaMode() (os.FileMode, int, error) {
	n, e := strconv.ParseUint(p.FolderMode, 8, 9)
	if e != nil || len(p.FolderMode) != 3 || n&0700 != 0700 {
		return 0, -1, fmt.Errorf("Use three octal digits starting with 7 for chmod Folder")
	}
	if p.FileMode != "" {
		n, err := strconv.ParseUint(p.FileMode, 8, 9)
		if err != nil || len(p.FileMode) != 3 || n&0600 != 0600 {
			return 0, -1, fmt.Errorf("Use three octal digits with owner read and write for files")
		}
	}
	if _, err := p.mediaUID(); err != nil {
		return 0, -1, err
	}
	group := strings.TrimSpace(p.MediaGroup)
	if group == "" {
		return os.FileMode(n), -1, nil
	}
	gid, e := strconv.ParseUint(group, 10, 31)
	if e != nil {
		g, err := user.LookupGroup(group)
		if err != nil {
			return 0, -1, fmt.Errorf("Unknown group %q. Try a numeric GID", group)
		}
		gid, e = strconv.ParseUint(g.Gid, 10, 31)
		if e != nil {
			return 0, -1, e
		}
	}
	return os.FileMode(n), int(gid), nil
}
func (p Settings) setMediaMode(f *os.File) error {
	if !p.SetPermissions {
		return nil
	}
	mode, gid, e := p.mediaMode()
	if e != nil {
		return e
	}
	info, e := f.Stat()
	if e != nil {
		return e
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 {
			return fmt.Errorf("Skipping non-regular or hard-linked file")
		}
		mode &= 0666
		if p.FileMode != "" {
			n, _ := strconv.ParseUint(p.FileMode, 8, 9)
			mode = os.FileMode(n)
		}
	}
	uid, err := p.mediaUID()
	if err != nil {
		return err
	}
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if gid >= 0 || uid >= 0 {
		return f.Chown(uid, gid)
	}
	return nil
}
func (p Settings) mediaUID() (int, error) {
	name := strings.TrimSpace(p.MediaUser)
	if name == "" {
		return -1, nil
	}
	uid, e := strconv.ParseUint(name, 10, 31)
	if e != nil {
		u, err := user.Lookup(name)
		if err != nil {
			return -1, fmt.Errorf("Unknown owner %q. Try a numeric UID", name)
		}
		uid, e = strconv.ParseUint(u.Uid, 10, 31)
	}
	return int(uid), e
}
func (a *App) applyMediaMode(p Settings, root *os.Root, path string) {
	if !p.SetPermissions {
		return
	}
	info, e := root.Lstat(path)
	if e == nil && (info.Mode().IsRegular() || info.IsDir()) {
		var f *os.File
		f, e = root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if e == nil {
			defer f.Close()
			current, err := f.Stat()
			if err != nil || !os.SameFile(info, current) {
				return
			}
			e = p.setMediaMode(f)
		}
	}
	if e != nil {
		a.event("Permissions", path+" · "+e.Error())
	}
}
