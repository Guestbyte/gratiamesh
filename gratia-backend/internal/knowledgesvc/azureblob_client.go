package knowledgesvc

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
)

// AzureBlobObject is a listed blob reference.
type AzureBlobObject struct {
	Key  string
	Size int64
}

// NewAzureBlobClient builds a service client from inline config.
func NewAzureBlobClient(cfg *AzureBlobInlineConfig) (*azblob.Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("azure blob config is nil")
	}
	accountURL := normalizeAzureAccountURL(cfg.AccountURL)
	switch cfg.AuthType {
	case AzureBlobAuthAccountKey:
		accountName, err := azureStorageAccountName(accountURL)
		if err != nil {
			return nil, err
		}
		cred, err := azblob.NewSharedKeyCredential(accountName, cfg.AccountKey)
		if err != nil {
			return nil, fmt.Errorf("shared key credential: %w", err)
		}
		return azblob.NewClientWithSharedKeyCredential(accountURL, cred, nil)
	case AzureBlobAuthSAS:
		sasURL := accountURL
		token := strings.TrimPrefix(cfg.SASToken, "?")
		if token != "" {
			if strings.Contains(accountURL, "?") {
				sasURL = accountURL + "&" + token
			} else {
				sasURL = accountURL + "?" + token
			}
		}
		return azblob.NewClientWithNoCredential(sasURL, nil)
	case AzureBlobAuthClientSecret:
		cred, err := azidentity.NewClientSecretCredential(cfg.TenantID, cfg.ClientID, cfg.ClientSecret, nil)
		if err != nil {
			return nil, fmt.Errorf("client secret credential: %w", err)
		}
		return azblob.NewClient(accountURL, cred, nil)
	case AzureBlobAuthManagedIdentity:
		cred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			return nil, fmt.Errorf("default azure credential: %w", err)
		}
		return azblob.NewClient(accountURL, cred, nil)
	default:
		return nil, fmt.Errorf("unsupported auth_type %q", cfg.AuthType)
	}
}

func azureStorageAccountName(accountURL string) (string, error) {
	u, err := url.Parse(accountURL)
	if err != nil {
		return "", fmt.Errorf("parse account_url: %w", err)
	}
	host := strings.ToLower(strings.TrimSpace(u.Host))
	parts := strings.Split(host, ".")
	if len(parts) == 0 || parts[0] == "" {
		return "", fmt.Errorf("cannot derive storage account name from account_url")
	}
	return parts[0], nil
}

// ListAzureBlobsPage lists one page of blobs under a prefix.
func ListAzureBlobsPage(
	ctx context.Context,
	client *azblob.Client,
	container, prefix, marker string,
	pageSize int32,
) ([]AzureBlobObject, string, error) {
	if client == nil {
		return nil, "", fmt.Errorf("azure blob client is nil")
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	opts := &azblob.ListBlobsFlatOptions{Prefix: stringPtr(prefix)}
	if marker != "" {
		opts.Marker = &marker
	}
	max := int32(pageSize)
	opts.MaxResults = &max
	pager := client.NewListBlobsFlatPager(container, opts)
	if !pager.More() {
		return nil, "", nil
	}
	page, err := pager.NextPage(ctx)
	if err != nil {
		return nil, "", err
	}
	out := make([]AzureBlobObject, 0, len(page.Segment.BlobItems))
	for _, item := range page.Segment.BlobItems {
		if item.Name == nil {
			continue
		}
		size := int64(0)
		if item.Properties != nil && item.Properties.ContentLength != nil {
			size = *item.Properties.ContentLength
		}
		out = append(out, AzureBlobObject{Key: *item.Name, Size: size})
	}
	next := ""
	if page.NextMarker != nil {
		next = *page.NextMarker
	}
	return out, next, nil
}

// ListAllAzureBlobPrefix lists blobs up to maxList (0 = unlimited pages until cap).
func ListAllAzureBlobPrefix(ctx context.Context, client *azblob.Client, container, prefix string, maxList int) ([]AzureBlobObject, error) {
	var out []AzureBlobObject
	marker := ""
	for {
		page, next, err := ListAzureBlobsPage(ctx, client, container, prefix, marker, 500)
		if err != nil {
			return out, err
		}
		out = append(out, page...)
		if maxList > 0 && len(out) >= maxList {
			out = out[:maxList]
			break
		}
		if next == "" {
			break
		}
		marker = next
	}
	return out, nil
}

// DownloadAzureBlob reads full blob content.
func DownloadAzureBlob(ctx context.Context, client *azblob.Client, container, blobName string) ([]byte, error) {
	resp, err := client.DownloadStream(ctx, container, blobName, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
