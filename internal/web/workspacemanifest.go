package web

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"sync"

	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// workspaceInstallation is what a handler writing into this request's Workspace writes to: its
// manifest path and the Workspace that manifest installs, read from disk.
//
// The slug comes from the `workspaces` row, never from rendering.CurrentWorkspace. A Workspace with
// no manifest resolves to the zero Workspace there, whose slug is empty, and building a path from it
// aimed the first publish into every new Workspace at metadata/workspaces/.yaml (2026-09-30).
//
// A missing manifest is written here rather than refused: Workspaces created before creation began
// writing one have none, and this is where they heal, on their first write.
func workspaceInstallation(ctx context.Context, store *data.Store, cfg config.Config) (string, domain.Workspace, error) {
	row, ok := currentWorkspaceRow(ctx, store)
	if !ok {
		return "", domain.Workspace{}, errors.New("this request is in no workspace, so there is no installation to write to")
	}
	ws, _, err := installer.EnsureWorkspaceManifest(cfg.MetadataPath, cfg.TemplatePath, row.Slug)
	if err != nil {
		return "", domain.Workspace{}, err
	}
	return filepath.Join(cfg.MetadataPath, row.Slug+".yaml"), ws, nil
}

// ensureNewWorkspaceManifest gives a just-created Workspace its empty installation, so it is a
// Workspace the write paths can install into from its first request.
//
// Deliberately not followed by a reload. Reloading rebuilds the whole route table, which resets the
// registration rate limiter, and /register is a public route: reloading on every sign-up would let
// sign-ups clear their own limit. A request for a Workspace the process has not loaded reads its
// manifest instead (lateWorkspaces), and every write loads the manifest from disk.
//
// Written after the `workspaces` row, and a failure is logged rather than failing the creation: the
// row without a manifest is exactly what workspaceInstallation heals on the first write. The reverse
// order would leave a manifest for a Workspace that does not exist, and the loader would load it.
func ensureNewWorkspaceManifest(cfg config.Config, slug string) {
	if _, _, err := installer.EnsureWorkspaceManifest(cfg.MetadataPath, cfg.TemplatePath, slug); err != nil {
		log.Printf("workspace %q was created without its manifest; its first install or publish will write it: %v", slug, err)
	}
}

// lateWorkspaces holds the Workspaces made after the route table was built. An installation that is
// empty is still not the zero Workspace: the runtime's own pages (Home, Members) are part of it, so a
// request that fell back to the zero value was answered 404 until the next restart. A reload builds a
// new route table, and with it a new, empty lateWorkspaces.
type lateWorkspaces struct {
	mu     sync.Mutex
	loaded map[string]domain.Workspace
}

// get reads slug's manifest, writing the empty one first if there is none. A failure is logged and
// answered with the zero Workspace, and not remembered.
func (l *lateWorkspaces) get(cfg config.Config, slug string) domain.Workspace {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ws, ok := l.loaded[slug]; ok {
		return ws
	}
	if cfg.MetadataPath == "" {
		return domain.Workspace{}
	}
	ws, _, err := installer.EnsureWorkspaceManifest(cfg.MetadataPath, cfg.TemplatePath, slug)
	if err != nil {
		log.Printf("workspace %q is not loaded and its manifest cannot be read: %v", slug, err)
		return domain.Workspace{}
	}
	if l.loaded == nil {
		l.loaded = map[string]domain.Workspace{}
	}
	l.loaded[slug] = ws
	return ws
}
