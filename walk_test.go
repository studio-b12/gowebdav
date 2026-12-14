package gowebdav

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWalk(t *testing.T) {
	c, srv, fs, ctx := newServer(t)
	defer srv.Close()

	for _, name := range []string{"/test/z.txt", "/test/a 漢.txt"} {
		f, err := fs.OpenFile(ctx, name, os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	for _, tc := range []struct {
		name, root, skip string
		want             []string
	}{
		{"directory", "/", "", []string{"/", "/hello.txt", "/test", "/test/a 漢.txt", "/test/test.txt", "/test/z.txt"}},
		{"skip directory", "/", "/test", []string{"/", "/hello.txt", "/test"}},
		{"skip file siblings", "/test", "/test/a 漢.txt", []string{"/test", "/test/a 漢.txt"}},
		{"file root", "/hello.txt", "", []string{"/hello.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var visited []string
			err := c.Walk(tc.root, func(name string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				visited = append(visited, name)
				if name == tc.skip {
					return filepath.SkipDir
				}
				return nil
			})
			if err != nil || !reflect.DeepEqual(visited, tc.want) {
				t.Fatalf("Walk: got %v, %v; want %v", visited, err, tc.want)
			}
		})
	}
}

func TestWalkErrors(t *testing.T) {
	c, srv, _, _ := newServer(t)
	defer srv.Close()

	stop := errors.New("stop")
	if err := c.Walk("/", func(_ string, _ os.FileInfo, _ error) error { return stop }); err != stop {
		t.Fatalf("Walk returned %v, want %v", err, stop)
	}
	calls := 0
	err := c.Walk("/missing", func(name string, info os.FileInfo, err error) error {
		calls++
		if name != "/missing" || info != nil || !IsErrNotFound(err) {
			t.Fatalf("callback got %q, %v, %v", name, info, err)
		}
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("Walk made %d callbacks and returned %v", calls, err)
	}
}

func TestWalkDirectoryListing(t *testing.T) {
	c, srv, _, _ := newServer(t)
	defer srv.Close()

	listings := 0
	c.SetInterceptor(func(method string, rq *http.Request) {
		if method == "PROPFIND" && rq.Header.Get("Depth") == "1" && rq.URL.Path == "/test/" {
			listings++
			rq.URL.Path = "/missing/"
		}
	})
	if err := c.Walk("/test", func(string, os.FileInfo, error) error {
		return filepath.SkipDir
	}); err != nil || listings != 0 {
		t.Fatalf("skipped directory: %d listings, %v", listings, err)
	}

	calls := 0
	err := c.Walk("/test", func(name string, info os.FileInfo, err error) error {
		calls++
		if name != "/test" || info == nil || !info.IsDir() {
			t.Fatalf("callback got %q, %v, %v", name, info, err)
		}
		if calls == 2 && !IsErrNotFound(err) {
			t.Fatalf("second callback returned %v, want HTTP 404", err)
		}
		return nil
	})
	if err != nil || listings != 1 || calls != 2 {
		t.Fatalf("directory listing: %d listings, %d callbacks, %v", listings, calls, err)
	}
}
