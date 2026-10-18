package knowledgesvc

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gratia/internal/ssrf"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// GitFileEntry is a syncable file inside a cloned repo.
type GitFileEntry struct {
	RelPath string
	AbsPath string
	Size    int64
}

// CloneGitRepo shallow-clones the repo into destDir and returns HEAD commit SHA.
func CloneGitRepo(ctx context.Context, cfg GitRepoConfig, branch, destDir string) (string, error) {
	cloneURL := cfg.HTTPSCloneURL()
	if err := ssrf.AssertSafeHTTPURL(cloneURL); err != nil {
		return "", fmt.Errorf("unsafe repo_url: %w", err)
	}
	if err := os.RemoveAll(destDir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return "", err
	}
	auth := &githttp.BasicAuth{
		Username: cfg.UserName,
		Password: cfg.UserPAT,
	}
	opts := &git.CloneOptions{
		URL:           cloneURL,
		Auth:          auth,
		Depth:         1,
		SingleBranch:  true,
		Progress:      nil,
		Tags:          git.NoTags,
		RemoteName:    "origin",
	}
	branch = strings.TrimSpace(branch)
	if branch != "" {
		opts.ReferenceName = plumbing.NewBranchReferenceName(branch)
	}
	repo, err := git.PlainCloneContext(ctx, destDir, false, opts)
	if err != nil {
		return "", fmt.Errorf("git clone: %w", err)
	}
	head, err := repo.Head()
	if err != nil {
		return "", err
	}
	return head.Hash().String(), nil
}

// ListGitSyncableFiles walks a cloned repo and returns ingestible files.
func ListGitSyncableFiles(root, pathPrefix string) ([]GitFileEntry, error) {
	root = filepath.Clean(root)
	pathPrefix = strings.Trim(strings.ReplaceAll(pathPrefix, "\\", "/"), "/")
	var out []GitFileEntry
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = strings.ReplaceAll(rel, "\\", "/")
		if pathPrefix != "" {
			if rel == pathPrefix {
				// ok — file exactly at prefix path unlikely
			} else if !strings.HasPrefix(rel, pathPrefix+"/") {
				return nil
			}
		}
		if !isSyncableKey(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, GitFileEntry{
			RelPath: rel,
			AbsPath: path,
			Size:    info.Size(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

// ReadGitFile reads file bytes from a cloned working tree.
func ReadGitFile(absPath string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 32 * 1024 * 1024
	}
	f, err := os.Open(absPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxBytes))
}
