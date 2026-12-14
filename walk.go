package gowebdav

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Walk visits root and its descendants in lexical order, using filepath.WalkFunc
// to report entries and errors. Paths are remote paths with slash separators.
// Returning filepath.SkipDir for a directory skips its subtree without listing it;
// returning it for a file skips the remaining entries in that file's directory.
//
// Walk lists one directory at a time, so the server need not support Depth: infinity.
func (c *Client) Walk(root string, fn filepath.WalkFunc) error {
	info, err := c.Stat(root)
	if err == nil {
		if file, ok := info.(*File); info == nil || (ok && file == nil) {
			err = NewPathError("Walk", root, 404)
		}
	}
	if err != nil {
		err = fn(root, nil, err)
	} else {
		err = c.walk(root, info, fn)
	}
	if err == filepath.SkipDir {
		return nil
	}
	return err
}

func (c *Client) walk(name string, info os.FileInfo, fn filepath.WalkFunc) error {
	if err := fn(name, info, nil); err != nil || !info.IsDir() {
		return err
	}
	children, err := c.ReadDir(name)
	if err != nil {
		return fn(name, info, err)
	}
	sort.SliceStable(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })

	for _, child := range children {
		base := child.Name()
		if base == "" || base == "." || base == ".." || strings.Contains(base, "/") {
			err := NewPathErrorErr("Walk", name, fmt.Errorf("invalid entry name %q", base))
			if err := fn(name, info, err); err != nil {
				return err
			}
			continue
		}
		err := c.walk(Join(name, base), child, fn)
		if err == filepath.SkipDir && child.IsDir() {
			continue
		}
		if err == filepath.SkipDir {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}
