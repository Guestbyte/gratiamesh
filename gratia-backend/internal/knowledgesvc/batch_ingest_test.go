package knowledgesvc

import "testing"

func TestBatchSyncOwner(t *testing.T) {
	cases := map[string]string{
		"s3":           IndexOwnerS3Sync,
		"drive":        IndexOwnerDriveSync,
		"git":          IndexOwnerGitSync,
		"web":          IndexOwnerWebSync,
		"microsoft365": IndexOwnerMicrosoft365Sync,
		"azure_blob":   IndexOwnerAzureBlobSync,
		"sftp":         IndexOwnerSFTPSync,
		"rss":          "",
		"upload":       "",
	}
	for source, want := range cases {
		if got := batchSyncOwner(source); got != want {
			t.Fatalf("source %q: got %q want %q", source, got, want)
		}
	}
}
