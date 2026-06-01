package datasources

import (
	"context"

	"gratia/internal/knowledgesvc"
)

func probeDrive(ctx context.Context, configJSON []byte) ProbeResult {
	sa, err := knowledgesvc.ParseServiceAccountJSON(configJSON)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	svc, err := knowledgesvc.NewDriveService(ctx, sa)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	_, err = knowledgesvc.ListDriveFilesPage(ctx, svc, "", "", 1)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	return ProbeResult{OK: true, Message: "connected"}
}
