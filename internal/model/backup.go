// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import "time"

// Backup is what the System page shows about the app's own backup. Only
// the owner's own data has one.
type Backup struct {
	// Folder is where the backups are kept, as the app sees it.
	Folder  string     `json:"folder"`
	Running bool       `json:"running"`
	Last    *BackupRun `json:"last"`
}

// BackupRun is the outcome of one backup.
type BackupRun struct {
	Time time.Time `json:"time"`
	Ok   bool      `json:"ok"`
	// Bytes is the size of the backup on disk.
	Bytes int64 `json:"bytes"`
	// Text is the reason it failed, or what it holds when it worked.
	Text string `json:"text"`
}
