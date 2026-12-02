// Package agenthome owns the on-disk .gaze artifact tree: plan documents,
// revisions, reserved memory, scripts and temp files. Plan bodies are file-
// authoritative; the database only indexes them.
package agenthome

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	envHome      = "GAZE_HOME"
	defaultHome  = ".gaze"
	plansDir     = "plans"
	memoryDir    = "memory"
	scriptsDir   = "scripts"
	tmpDir       = "tmp"
	revisionsDir = "revisions"
	planFileName = "plan.md"
	metaFileName = "meta.json"
	maxPlanBytes = 1 << 20
)

var safeSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// Home is a rooted .gaze directory.
type Home struct {
	root string
}

// PlanMeta is the sidecar written next to plan.md. The database remains the
// queryable index; this file keeps the directory self-describing.
type PlanMeta struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	SessionID   string    `json:"session_id"`
	Title       string    `json:"title"`
	Status      string    `json:"status"`
	Revision    int       `json:"revision"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ResolveRoot returns GAZE_HOME when set; otherwise it prefers the repository
// root .gaze for local `go run ./cmd/server` (cwd app/) and falls back to
// ./.gaze inside the container.
func ResolveRoot() string {
	if value := strings.TrimSpace(os.Getenv(envHome)); value != "" {
		if abs, err := filepath.Abs(value); err == nil {
			return abs
		}
		return value
	}
	if cwd, err := os.Getwd(); err == nil {
		parent := filepath.Dir(cwd)
		if filepath.Base(cwd) == "app" && looksLikeRepoRoot(parent) {
			return filepath.Join(parent, defaultHome)
		}
	}
	if abs, err := filepath.Abs(defaultHome); err == nil {
		return abs
	}
	return defaultHome
}

func looksLikeRepoRoot(dir string) bool {
	for _, marker := range []string{"frontend", "deployments", "docs"} {
		if info, err := os.Stat(filepath.Join(dir, marker)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// New creates the home directory layout.
func New(root string) (*Home, error) {
	if strings.TrimSpace(root) == "" {
		root = ResolveRoot()
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	home := &Home{root: abs}
	for _, dir := range []string{plansDir, memoryDir, scriptsDir, tmpDir} {
		if err := os.MkdirAll(filepath.Join(abs, dir), 0o750); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return home, nil
}

// Root returns the absolute home path.
func (h *Home) Root() string {
	if h == nil {
		return ""
	}
	return h.root
}

// PlanDir returns the absolute directory for one plan.
func (h *Home) PlanDir(workspaceID, sessionID, planID string) (string, error) {
	for _, segment := range []string{workspaceID, sessionID, planID} {
		if !safeSegment.MatchString(segment) {
			return "", fmt.Errorf("invalid artifact id %q", segment)
		}
	}
	return filepath.Join(h.root, plansDir, workspaceID, sessionID, planID), nil
}

// RelativePlanPath returns the plan.md path stored in agent_plans.file_path.
func (h *Home) RelativePlanPath(workspaceID, sessionID, planID string) (string, error) {
	if _, err := h.PlanDir(workspaceID, sessionID, planID); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(plansDir, workspaceID, sessionID, planID, planFileName)), nil
}

// EnsurePlan creates the plan directory and plan.md when missing.
func (h *Home) EnsurePlan(workspaceID, sessionID, planID, title, status string, revision int) (string, error) {
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dir, revisionsDir), 0o750); err != nil {
		return "", err
	}
	planPath := filepath.Join(dir, planFileName)
	if _, err := os.Stat(planPath); errors.Is(err, os.ErrNotExist) {
		if err := writeFileAtomic(planPath, []byte("")); err != nil {
			return "", err
		}
	}
	if err := h.WriteMeta(PlanMeta{
		ID: planID, WorkspaceID: workspaceID, SessionID: sessionID,
		Title: title, Status: status, Revision: revision, UpdatedAt: time.Now(),
	}); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(plansDir, workspaceID, sessionID, planID, planFileName)), nil
}

// ReadPlan returns the current plan body.
func (h *Home) ReadPlan(workspaceID, sessionID, planID string) (string, error) {
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(dir, planFileName))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// WritePlan overwrites the plan body and refreshes meta.updated_at. The
// sidecar is refreshed first: the body is authoritative, so a missing sidecar
// must not turn an already-committed body write into a reported failure.
func (h *Home) WritePlan(workspaceID, sessionID, planID, content string) error {
	if len(content) > maxPlanBytes {
		return fmt.Errorf("plan exceeds %d bytes", maxPlanBytes)
	}
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, revisionsDir), 0o750); err != nil {
		return err
	}
	if meta, readErr := h.ReadMeta(workspaceID, sessionID, planID); readErr == nil {
		meta.UpdatedAt = time.Now()
		if err := h.WriteMeta(meta); err != nil {
			return err
		}
	}
	return writeFileAtomic(filepath.Join(dir, planFileName), []byte(content))
}

// SnapshotRevision copies content into revisions/NNNN.md and returns the
// revision number.
func (h *Home) SnapshotRevision(workspaceID, sessionID, planID, content string, revision int) error {
	if revision <= 0 {
		return fmt.Errorf("invalid revision %d", revision)
	}
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return err
	}
	revDir := filepath.Join(dir, revisionsDir)
	if err := os.MkdirAll(revDir, 0o750); err != nil {
		return err
	}
	name := fmt.Sprintf("%04d.md", revision)
	return writeFileAtomic(filepath.Join(revDir, name), []byte(content))
}

// ReadRevision returns one historical revision body.
func (h *Home) ReadRevision(workspaceID, sessionID, planID string, revision int) (string, error) {
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(dir, revisionsDir, fmt.Sprintf("%04d.md", revision)))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// WriteMeta writes meta.json atomically.
func (h *Home) WriteMeta(meta PlanMeta) error {
	dir, err := h.PlanDir(meta.WorkspaceID, meta.SessionID, meta.ID)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, metaFileName), raw)
}

// ReadMeta reads meta.json for one plan.
func (h *Home) ReadMeta(workspaceID, sessionID, planID string) (PlanMeta, error) {
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return PlanMeta{}, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, metaFileName))
	if err != nil {
		return PlanMeta{}, err
	}
	var meta PlanMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return PlanMeta{}, err
	}
	return meta, nil
}

// DeletePlan removes one plan directory.
func (h *Home) DeletePlan(workspaceID, sessionID, planID string) error {
	dir, err := h.PlanDir(workspaceID, sessionID, planID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// DeleteSession removes a session's plans and temp/script artifacts.
func (h *Home) DeleteSession(workspaceID, sessionID string) error {
	if !safeSegment.MatchString(workspaceID) || !safeSegment.MatchString(sessionID) {
		return fmt.Errorf("invalid artifact id")
	}
	for _, path := range []string{
		filepath.Join(h.root, plansDir, workspaceID, sessionID),
		filepath.Join(h.root, scriptsDir, sessionID),
		filepath.Join(h.root, tmpDir, sessionID),
	} {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	return nil
}

// CleanupTemps removes script/temp session directories older than maxAge. A
// directory is stale only when its newest entry (recursively) is older than
// the cutoff, so long-running sessions are not deleted while still in use.
func (h *Home) CleanupTemps(maxAge time.Duration) (int, error) {
	cutoff := time.Now().Add(-maxAge)
	removed := 0
	var firstErr error
	for _, base := range []string{scriptsDir, tmpDir} {
		entries, err := os.ReadDir(filepath.Join(h.root, base))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, entry := range entries {
			path := filepath.Join(h.root, base, entry.Name())
			if newestModTime(path).After(cutoff) {
				continue
			}
			if err := os.RemoveAll(path); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			removed++
		}
	}
	return removed, firstErr
}

func newestModTime(root string) time.Time {
	newest := time.Time{}
	_ = filepath.WalkDir(root, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, statErr := entry.Info()
		if statErr == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return err
	}
	return os.Rename(name, path)
}
