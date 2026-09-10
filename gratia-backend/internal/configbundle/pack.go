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

// Unpack reads a .tar.gz into a path→content map.
func Unpack(data []byte) (map[string][]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("configbundle: gzip open: %w", err)
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	out := map[string][]byte{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("configbundle: tar next: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != 0 {
			continue
		}
		name := path.Clean(hdr.Name)
		if strings.HasPrefix(name, "..") || strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("configbundle: unsafe path %q", hdr.Name)
		}
		const maxFile = 32 << 20 // 32 MiB per file
		if hdr.Size > maxFile {
			return nil, fmt.Errorf("configbundle: file too large %s", name)
		}
		body, err := io.ReadAll(io.LimitReader(tr, maxFile+1))
		if err != nil {
			return nil, fmt.Errorf("configbundle: read %s: %w", name, err)
		}
		if int64(len(body)) > maxFile {
			return nil, fmt.Errorf("configbundle: file too large %s", name)
		}
		out[name] = body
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
