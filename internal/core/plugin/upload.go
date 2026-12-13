package plugin

import "time"

// UploadedPackage is a package a run uploaded for its own Task: one from a
// private source or one the Agent built. It is stored once per digest, like a
// release's bytes, but it is not a release: nobody published it, it is not in
// the catalog, and no space can activate it. A Task reaches it only through an
// environment entry its own run staged. See
// docs/design/plugin-space-distribution.md §16.
type UploadedPackage struct {
	// Digest identifies the package; it is the labelled SHA-256 the server
	// calculated over the bytes it stored.
	Digest     string `json:"digest"`
	PluginName string `json:"plugin_name"`
	Version    string `json:"version"`
	ObjectKey  string `json:"object_key"`
	SizeBytes  int64  `json:"size_bytes"`
	// Inspection is the same report a release keeps, so a later run applies
	// the same executable-content gate without reading the bytes again.
	Inspection Inspection `json:"inspection"`
	CreatedAt  time.Time  `json:"created_at"`
}
