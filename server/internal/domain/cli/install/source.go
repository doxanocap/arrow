package install

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const maxArtifactBytes = 512 << 20

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)

// updateSource serves latest, checksums.txt and the release archives from a
// folder or an http(s) address, so a local test and a later publication use
// the same code.
type updateSource struct {
	base   string
	remote bool
	client *http.Client
}

func newUpdateSource(raw string) (*updateSource, error) {
	if raw == "" {
		return nil, errors.New("ARROW_SOURCE is not set: give a folder or URL with the release files")
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return nil, errors.New("ARROW_SOURCE holds an invalid URL")
		}
		return &updateSource{base: strings.TrimRight(raw, "/"), remote: true, client: &http.Client{Timeout: 5 * time.Minute}}, nil
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return nil, errors.New("ARROW_SOURCE holds an invalid path")
	}
	return &updateSource{base: abs}, nil
}

func (s *updateSource) open(ctx context.Context, name string) (io.ReadCloser, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return nil, errors.New("invalid release file name")
	}
	if !s.remote {
		return os.Open(filepath.Join(s.base, name))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("source not reachable: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("source returned %d for %s", resp.StatusCode, name)
	}
	return resp.Body, nil
}

func (s *updateSource) readSmall(ctx context.Context, name string) (string, error) {
	r, err := s.open(ctx, name)
	if err != nil {
		return "", err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	return string(data), err
}

// latest returns the newest published version.
func (s *updateSource) latest(ctx context.Context) (string, error) {
	text, err := s.readSmall(ctx, "latest")
	if err != nil {
		return "", err
	}
	version := strings.TrimSpace(text)
	if !versionPattern.MatchString(version) {
		return "", errors.New("the latest file holds an invalid version")
	}
	return version, nil
}

func archiveName(version string) string {
	return fmt.Sprintf("arrow_%s_darwin_%s.tar.gz", version, runtime.GOARCH)
}

// fetchBinary downloads the archive for version, checks its sha256 against
// checksums.txt and writes the extracted binary to a new file inside dir. The
// caller owns that file.
func (s *updateSource) fetchBinary(ctx context.Context, version, dir string) (string, error) {
	name := archiveName(version)
	sums, err := s.readSmall(ctx, "checksums.txt")
	if err != nil {
		return "", err
	}
	want := checksumFor(sums, name)
	if want == "" {
		return "", fmt.Errorf("checksums.txt has no entry for %s", name)
	}
	archive, err := os.CreateTemp(dir, ".arrow-archive-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	body, err := s.open(ctx, name)
	if err != nil {
		return "", err
	}
	defer body.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(archive, hash), io.LimitReader(body, maxArtifactBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxArtifactBytes {
		return "", errors.New("the archive is larger than allowed")
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return "", errors.New("archive checksum does not match; update stopped")
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return extractBinary(archive, dir)
}

// checksumFor reads shasum-style lines: "<sha256>  <file>".
func checksumFor(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name && len(fields[0]) == 64 {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

func extractBinary(archive io.Reader, dir string) (string, error) {
	zr, err := gzip.NewReader(archive)
	if err != nil {
		return "", errors.New("the archive is damaged")
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", errors.New("the archive has no arrow file")
		}
		if err != nil {
			return "", errors.New("the archive is damaged")
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != "arrow" {
			continue
		}
		out, err := os.CreateTemp(dir, ".arrow-new-*")
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(out, io.LimitReader(tr, maxArtifactBytes)); err != nil {
			out.Close()
			os.Remove(out.Name())
			return "", err
		}
		if err := out.Chmod(0o755); err != nil {
			out.Close()
			os.Remove(out.Name())
			return "", err
		}
		if err := out.Close(); err != nil {
			os.Remove(out.Name())
			return "", err
		}
		return out.Name(), nil
	}
}

// versionNewer reports whether candidate is a newer release than current.
// A development build ("dev" or any unparsable version) is always older.
func versionNewer(candidate, current string) bool {
	c, ok := parseVersion(candidate)
	if !ok {
		return false
	}
	cur, ok := parseVersion(current)
	if !ok {
		return true
	}
	for i := range c {
		if c[i] != cur[i] {
			return c[i] > cur[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	core, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
