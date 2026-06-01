package knowledgesvc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

// GitProbeResult is returned by git-probe API.
type GitProbeResult struct {
	OK      bool              `json:"ok"`
	Message string            `json:"message,omitempty"`
	Sample  *GitProbeSample   `json:"sample,omitempty"`
}

type GitProbeSample struct {
	CommitSHA string   `json:"commit_sha,omitempty"`
	FileNames []string `json:"file_names,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
}

// ProbeGitConnection clones shallow and lists sample file names.
func ProbeGitConnection(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	pathPrefix, branch string,
) (*GitProbeResult, error) {
	conn, err := ResolveGitConnectionFromProbeInput(ctx, q, mode, datasourceID, inlineJSON, pathPrefix, branch)
	if err != nil {
		return &GitProbeResult{OK: false, Message: err.Error()}, nil
	}
	tmp, err := os.MkdirTemp("", "gratia-git-probe-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	sha, err := CloneGitRepo(ctx, conn.Config, conn.Branch, tmp)
	if err != nil {
		return &GitProbeResult{OK: false, Message: err.Error()}, nil
	}
	files, err := ListGitSyncableFiles(tmp, conn.PathPrefix)
	if err != nil {
		return &GitProbeResult{OK: false, Message: err.Error()}, nil
	}
	sample := &GitProbeSample{CommitSHA: sha}
	const maxNames = 12
	for i, f := range files {
		if i >= maxNames {
			sample.Truncated = true
			break
		}
		sample.FileNames = append(sample.FileNames, f.RelPath)
	}
	msg := fmt.Sprintf("connected — %d syncable file(s)", len(files))
	if len(files) == 0 {
		msg = "connected — no syncable files under path prefix (check branch and extensions)"
	}
	return &GitProbeResult{OK: true, Message: msg, Sample: sample}, nil
}

// GitDisplayLocation summarizes git source for UI.
type GitDisplayLocation struct {
	Mode       string
	RepoURL    string
	PathPrefix string
	Branch     string
	Datasource string
}

func GitDisplayLocationFor(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) GitDisplayLocation {
	loc := GitDisplayLocation{
		Mode:       strings.TrimSpace(pgText(k.GitConnectionMode)),
		PathPrefix: strings.TrimSpace(pgText(k.GitPathPrefix)),
		Branch:     strings.TrimSpace(pgText(k.GitBranch)),
	}
	if loc.Branch == "" {
		loc.Branch = "default"
	}
	switch loc.Mode {
	case "external_inline":
		if cfg, err := ParseGitRepoConfig(k.GitInlineConfig); err == nil {
			loc.RepoURL = cfg.RedactedRepoURL()
		}
	case "external_datasource":
		if k.DatasourceID.Valid {
			if ds, err := q.GetDatasourceByID(ctx, k.DatasourceID.UUID); err == nil {
				loc.Datasource = ds.Name
				if cfg, err := ParseGitRepoConfig(ds.Config); err == nil {
					loc.RepoURL = cfg.RedactedRepoURL()
				}
			}
		}
	}
	return loc
}

// LoadDocumentBytesFromGit reads a file from a fresh shallow clone during ingest.
func LoadDocumentBytesFromGit(
	ctx context.Context,
	doc db.GratiaKnowledgeDocument,
	relPath string,
) ([]byte, string, error) {
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return nil, "", err
	}
	conn, err := ResolveGitConnection(ctx, q, k)
	if err != nil {
		return nil, "", err
	}
	tmp, err := os.MkdirTemp("", "gratia-git-ingest-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmp)
	if _, err := CloneGitRepo(ctx, conn.Config, conn.Branch, tmp); err != nil {
		return nil, "", err
	}
	abs := filepath.Join(tmp, filepath.FromSlash(relPath))
	raw, err := ReadGitFile(abs, 32*1024*1024)
	if err != nil {
		return nil, "", err
	}
	ct := guessContentType(doc.FileName)
	if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
		_ = storage.Default().Put(ctx, doc.StorageKey.String, ct, raw)
	}
	return raw, ct, nil
}
