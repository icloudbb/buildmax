package adapter

import (
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/icloudbb/buildmax/internal/config"
	"github.com/icloudbb/buildmax/internal/infra/sandbox"
	"github.com/icloudbb/buildmax/internal/util"
)

// SandboxUnavailable explains why this host cannot confine a sandboxed trial,
// or returns nil when it can.
//
// It runs the same confinement probe the runtime runs at startup rather than
// only checking that the backend is installed: a backend can be on PATH and
// still unable to confine anything, as bwrap is where unprivileged user
// namespaces are restricted. Every trial would then be refused one at a time
// by the subject's own fail-closed check, after paying to start it.
func SandboxUnavailable() error {
	dir, err := os.MkdirTemp("", "buildmax-eval-sandbox-check-")
	if err != nil {
		return fmt.Errorf("create sandbox check workspace: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	m, err := sandbox.NewManager(config.SandboxConfig{Enabled: true, FailIfUnavailable: true},
		util.FixedRoot(dir), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()
	if !m.Unavailable() {
		return nil
	}
	if reason := m.UnavailableReason(); reason != "" {
		return fmt.Errorf("no usable sandbox backend: %s", reason)
	}
	deps := m.Deps()
	miss := deps.FirstMissingRequired()
	return fmt.Errorf("no usable %s sandbox backend: %s is missing (%s)", deps.Backend, miss.Name, miss.Hint)
}
