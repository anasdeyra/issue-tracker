package issue

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// New holds the fields of an Issue about to be created.
type New struct {
	ID       string
	Title    string
	Labels   []string
	Assignee string
	Body     string
	Created  time.Time
}

// RenderNew produces the file `iss new` writes (FMT-16): LF line endings, and
// no labels, assignee or body block when they are empty.
func RenderNew(n New) ([]byte, error) {
	if !ValidID(n.ID) {
		return nil, fmt.Errorf("invalid ID %q", n.ID)
	}
	if strings.TrimSpace(n.Title) == "" {
		return nil, errors.New("title is empty")
	}
	title, err := encodeString(n.Title)
	if err != nil {
		return nil, fmt.Errorf("invalid title: %w", err)
	}
	var b strings.Builder
	b.WriteString("---\nid: " + n.ID + "\ntitle: " + title + "\n")
	b.WriteString("status: open  # open | in-progress | paused | closed\n")
	if len(n.Labels) > 0 {
		l, err := encodeLabels(n.Labels)
		if err != nil {
			return nil, err
		}
		b.WriteString("labels: " + l + "\n")
	}
	if n.Assignee != "" {
		a, err := encodeString(n.Assignee)
		if err != nil {
			return nil, fmt.Errorf("invalid assignee: %w", err)
		}
		b.WriteString("assignee: " + a + "\n")
	}
	b.WriteString("created: " + n.Created.UTC().Format(timeLayout) + "\n---\n")
	if body := strings.ReplaceAll(n.Body, "\r\n", "\n"); body != "" {
		b.WriteString("\n" + body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}
	return []byte(b.String()), nil
}

// WriteAtomic writes data to path through a temporary file in the same
// directory and a rename, so a crash never leaves a partial file (FMT-23).
// The temporary name does not end in .md and is removed on failure (NFR-3).
func WriteAtomic(path string, data []byte) (err error) {
	dir, base := filepath.Split(path)
	tmp, err := os.CreateTemp(dir, "."+base+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	mode := os.FileMode(0o644)
	if st, statErr := os.Stat(path); statErr == nil {
		mode = st.Mode().Perm()
	}
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	// Windows cannot chmod an open file; the default mode is fine there.
	if err = tmp.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
