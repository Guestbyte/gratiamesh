package configbundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

const (
	maxBundleCompressedBytes = 64 << 20
	maxBundleExpandedBytes   = 128 << 20
	maxBundleEntries         = 256
	maxBundleFileBytes       = 32 << 20
)

type boundedCountingReader struct {
	reader io.Reader
	limit  int64
	read   int64
}

func (r *boundedCountingReader) Read(p []byte) (int, error) {
	remaining := r.limit - r.read
	if remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := r.reader.Read(p)
	r.read += int64(n)
	return n, err
}

// Pack builds a gzip-compressed tar from a path→content map.
// Paths should be relative (e.g. "gratia-bundle-v1/manifest.yaml").
func Pack(files map[string][]byte) ([]byte, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("configbundle: pack empty file set")
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	// Stable order for deterministic sha.
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sortStrings(paths)

	now := time.Now().UTC()
	for _, p := range paths {
		body := files[p]
		hdr := &tar.Header{
			Name:    p,
			Mode:    0o644,
			Size:    int64(len(body)),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return nil, fmt.Errorf("configbundle: tar header %s: %w", p, err)
		}
		if _, err := tw.Write(body); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return nil, fmt.Errorf("configbundle: tar write %s: %w", p, err)
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return nil, fmt.Errorf("configbundle: tar close: %w", err)
	}
	if err := gz.Close(); err != nil {
		return nil, fmt.Errorf("configbundle: gzip close: %w", err)
	}
	return buf.Bytes(), nil
}

// Unpack reads a bounded .tar.gz into a path→content map.
func Unpack(data []byte) (map[string][]byte, error) {
	return unpackWithLimits(data, maxBundleCompressedBytes, maxBundleExpandedBytes, maxBundleEntries, maxBundleFileBytes)
}

func unpackWithLimits(data []byte, maxCompressed, maxExpanded int64, maxEntries int, maxFile int64) (map[string][]byte, error) {
	if maxCompressed < 0 || maxExpanded < 0 || maxEntries < 0 || maxFile < 0 {
		return nil, fmt.Errorf("configbundle: invalid archive limits")
	}
	if int64(len(data)) > maxCompressed {
		return nil, fmt.Errorf("configbundle: compressed archive exceeds limit")
	}
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("configbundle: gzip open: %w", err)
	}
	defer gr.Close()
	if maxExpanded == int64(^uint64(0)>>1) {
		return nil, fmt.Errorf("configbundle: invalid archive expanded limit")
	}
	bounded := &boundedCountingReader{reader: gr, limit: maxExpanded + 1}
	tr := tar.NewReader(bounded)
	out := map[string][]byte{}
	var expanded int64
	entries := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if bounded.read > maxExpanded {
				return nil, fmt.Errorf("configbundle: expanded archive exceeds limit")
			}
			return nil, fmt.Errorf("configbundle: tar next: %w", err)
		}
		entries++
		if entries > maxEntries {
			return nil, fmt.Errorf("configbundle: archive has too many entries")
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != 0 {
			continue
		}
		name := path.Clean(hdr.Name)
		if strings.HasPrefix(name, "..") || strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("configbundle: unsafe path %q", hdr.Name)
		}
		if hdr.Size < 0 || hdr.Size > maxFile {
			return nil, fmt.Errorf("configbundle: file too large %s", name)
		}
		remaining := maxExpanded - expanded
		if remaining < 0 || hdr.Size > remaining {
			return nil, fmt.Errorf("configbundle: expanded archive exceeds limit")
		}
		readLimit := maxFile
		if remaining < readLimit {
			readLimit = remaining
		}
		body, err := io.ReadAll(io.LimitReader(tr, readLimit+1))
		if err != nil {
			return nil, fmt.Errorf("configbundle: read %s: %w", name, err)
		}
		if int64(len(body)) > readLimit {
			return nil, fmt.Errorf("configbundle: expanded archive exceeds limit")
		}
		expanded += int64(len(body))
		out[name] = body
	}
	if _, err := io.Copy(io.Discard, bounded); err != nil {
		return nil, fmt.Errorf("configbundle: drain archive: %w", err)
	}
	if bounded.read > maxExpanded {
		return nil, fmt.Errorf("configbundle: expanded archive exceeds limit")
	}
	return out, nil
}

// SHA256Hex returns the hex digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sortStrings(ss []string) {
	// insertion sort — small n (bundle file counts are tiny)
	for i := 1; i < len(ss); i++ {
		j := i
		for j > 0 && ss[j-1] > ss[j] {
			ss[j-1], ss[j] = ss[j], ss[j-1]
			j--
		}
	}
}
