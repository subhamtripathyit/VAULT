package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"

	"vault/internal/database"
)

var backupConfirmation = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (a *API) backup(w http.ResponseWriter, r *http.Request, owner string, parts []string) {
	if r.Method == http.MethodGet && len(parts) == 1 {
		backup, err := a.Store.ExportBackup(r.Context(), owner)
		if err != nil {
			respondError(w, err)
			return
		}
		data, err := json.MarshalIndent(backup, "", "  ")
		if err != nil {
			respondError(w, err)
			return
		}
		if len(data) > database.BackupLimit {
			failure(w, 413, "Backup exceeds the supported 8 MiB size")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="vault-backup.json"`)
		_, _ = w.Write(data)
		return
	}
	if r.Method != http.MethodPost || len(parts) != 2 || (parts[1] != "preview" && parts[1] != "restore") {
		failure(w, 405, "Unsupported backup operation")
		return
	}
	confirmation := ""
	if parts[1] == "restore" {
		confirmation = r.Header.Get("Backup-Confirmation")
		if !backupConfirmation.MatchString(confirmation) {
			failure(w, 400, "Preview and confirm this backup before restoring")
			return
		}
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, database.BackupLimit))
	if err != nil {
		failure(w, 400, "Could not read backup. The maximum size is 8 MiB.")
		return
	}
	preview, err := a.Store.RestoreBackup(r.Context(), owner, raw, confirmation)
	if errors.Is(err, database.ErrConflict) {
		failure(w, 409, "Records or backup changed since preview. Preview again before restoring.")
		return
	}
	if err != nil {
		respondError(w, err)
		return
	}
	write(w, 200, preview)
}
