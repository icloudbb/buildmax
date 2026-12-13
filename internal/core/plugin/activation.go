package plugin

import (
	"errors"
	"time"
)

// ErrAlreadyActivated means the space already has an activation for this
// plugin. Moving to another release is a pin change, not a second activation,
// which is why the two are different calls.
var ErrAlreadyActivated = errors.New("this space has already activated this plugin")

// Curation is a space's answer to who fills its activation list.
//
// The modes differ in that and nothing else: both produce a pinned activation
// with the same digest, audit event, and trace provenance. See
// docs/design/plugin-space-distribution.md §4.1.
type Curation string

const (
	// CurationOpen lets an agent name any catalog plugin and creates the
	// activation the first time one does. It is the default because the gate
	// that crosses spaces is operator eligibility, not a space's housekeeping.
	CurationOpen Curation = "open"
	// CurationCurated requires an admin to activate a plugin before an
	// agent may name it.
	CurationCurated Curation = "curated"
)

// ValidCuration reports whether s is a mode that may be stored. The write
// path checks it so the read path has only two values to consider.
func ValidCuration(s Curation) bool {
	return s == CurationOpen || s == CurationCurated
}

// NormalizeCuration reads a stored value. Empty is open: a space that has
// never set the mode has not asked to be restricted.
func NormalizeCuration(s string) Curation {
	if Curation(s) == CurationCurated {
		return CurationCurated
	}
	return CurationOpen
}

// Acquisition is a space's answer to whether a running agent may add a plugin
// to its own Task. It is separate from curation: curation bounds what the
// space's runs may use, acquisition decides whether a run may extend its own
// set within that bound. Ordinary Task execution authority does not imply it.
// See docs/design/plugin-space-distribution.md §16.
type Acquisition string

const (
	// AcquisitionOff refuses every add. It is the default: a space has not
	// granted its runs plugin-management authority until an admin says so.
	AcquisitionOff Acquisition = "off"
	// AcquisitionCatalog lets a run stage a plugin from the space's activation
	// ceiling for its own Task: a release somebody published, and in a curated
	// space one an admin activated.
	AcquisitionCatalog Acquisition = "catalog"
	// AcquisitionAny also lets a run upload a package of its own — one from a
	// private source or one it built — which nobody published or reviewed.
	// It is a separate value because allowing a choice from the catalog is not
	// consent to unreviewed content.
	AcquisitionAny Acquisition = "any"
)

// ValidAcquisition reports whether a is a value that may be stored.
func ValidAcquisition(a Acquisition) bool {
	return a == AcquisitionOff || a == AcquisitionCatalog || a == AcquisitionAny
}

// NormalizeAcquisition reads a stored value. Anything unknown is off.
func NormalizeAcquisition(s string) Acquisition {
	if a := Acquisition(s); ValidAcquisition(a) {
		return a
	}
	return AcquisitionOff
}

// AllowsCatalog reports whether a run may add a release from the activation
// ceiling.
func (a Acquisition) AllowsCatalog() bool {
	return a == AcquisitionCatalog || a == AcquisitionAny
}

// AllowsUploads reports whether a run may add a package it uploaded.
func (a Acquisition) AllowsUploads() bool { return a == AcquisitionAny }

// ActivationOrigin says who put an activation there.
type ActivationOrigin string

const (
	// ActivationCurated is an activation an admin made deliberately.
	ActivationCurated ActivationOrigin = "curated"
	// ActivationAutomatic is one created because an agent named the
	// plugin in an open-mode space. It is labelled so a space's list reads as the
	// history it is rather than as one somebody curated.
	ActivationAutomatic ActivationOrigin = "automatic"
)

// Activation is one space's pinned use of one catalog plugin.
//
// The pin is the point. A release published after this row was written cannot
// change what a run loads — in either curation mode — until a person moves it.
type Activation struct {
	ID         string `json:"id"`
	SpaceID    string `json:"space_id"`
	PluginName string `json:"plugin_name"`
	Version    string `json:"version"`
	Digest     string `json:"digest"`
	// Enabled false suspends the activation without losing the pin. A suspended
	// activation fails the runs of the agents that name it rather than quietly
	// dropping the plugin from them.
	Enabled bool             `json:"enabled"`
	Origin  ActivationOrigin `json:"origin"`

	ActivatedBy string    `json:"activated_by"`
	ActivatedAt time.Time `json:"activated_at"`
	UpdatedBy   string    `json:"updated_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Pin is one resolved activation as a run receives it.
//
// It is the activation reduced to what materializing needs — which package, and
// the digest to check it against — because a worker has no business holding a
// space's activation record.
type Pin struct {
	PluginName string `json:"plugin_name"`
	Version    string `json:"version"`
	Digest     string `json:"digest"`
}

// ActivateInput pins one release for one space.
//
// Version and Digest are supplied rather than resolved here. The caller has
// already read the release to decide it may be activated at all, and a store
// that resolved again could pin bytes nobody checked.
type ActivateInput struct {
	SpaceID    string
	PluginName string
	Version    string
	Digest     string
	Origin     ActivationOrigin
	ActorID    string
}

// MovePinInput repoints an existing activation at another
// release. It is separate from activation because it is the action that needs a
// person to have read the new release's capability report.
type MovePinInput struct {
	SpaceID    string
	PluginName string
	Version    string
	Digest     string
	ActorID    string
}
