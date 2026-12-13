// Package filestore reads and writes the app's file stores. The runner keeps the files; a store
// holds only this app's files, and no name can leave it.
//
// The permission list declares each store as a data source named filestore:<name>:
//
//	data:
//	  - source: filestore:invoices
//
// [Open] returns the store as a [Store], which is an fs.FS, so fs.ReadFile and fs.WalkDir work
// with it. [Store.WriteFile] and [Store.Create] write a file, which appears, whole, only when the
// write succeeds; [Store.Mkdir], [Store.Remove] and [Store.Rename] change folders and names.
//
// Rules:
//
//   - Open each store once, in OnStart, and share it with the pages through the app's deps
//     package.
//   - Names are slash-separated paths inside the store, such as 2026/42.pdf, with no leading
//     slash, no . or .. parts and no control characters, of at most 1024 bytes, each part of at
//     most 255 bytes (E-FILE-001).
//   - A file is at most 1 GiB (E-FILE-002).
//   - [Store.Open] streams a file from the runner; [Store.ReadFile] reads it whole into memory, so
//     read large files with Open.
//   - Data files that .aicoded/files.json pins reach the store only through a preview or a
//     release, and the app starts without them: load them in the background.
//
// Read more in the guide docs/guides/file-stores.md and the tasks docs/tasks/upload-a-file.md and
// docs/tasks/ship-data-files.md, which aicoded explain and the aicoded.cloud MCP's howto print as
// guides/file-stores, tasks/upload-a-file and tasks/ship-data-files.
package filestore
