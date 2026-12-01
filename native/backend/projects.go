package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

type RecentProject = api.RecentProject

// CloseProject marks a project closed, keeping its sessions for a reopen.
func (c *Client) CloseProject(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.StoreCloseProject, api.ProjectIDOptions{ID: id})
	return err
}

// ReorderProjects stores the open projects' order; ids names every one. Each
// backend stores the order of its own.
func (c *Client) ReorderProjects(ctx context.Context, ids []string) error {
	for _, p := range c.split(ids) {
		if _, err := callMethod(ctx, p.client, api.StoreReorderProjects, api.ReorderProjectsOptions{IDs: p.keys}); err != nil {
			return err
		}
	}
	return nil
}

// RecentProjects returns the closed projects, the last one closed first, of
// every backend of c's window.
func (c *Client) RecentProjects(ctx context.Context) ([]RecentProject, error) {
	return c.RecentProjectsMatching(ctx, "")
}

// ClosedProjectCount counts every closed project, past RecentProjects' page.
func (c *Client) ClosedProjectCount(ctx context.Context) (int, error) {
	return c.ClosedProjectCountMatching(ctx, "")
}

// PickProject shows the backend's directory picker, nil when it is cancelled.
func (c *Client) PickProject(ctx context.Context) (*RecentProject, error) {
	p, err := callMethod(ctx, c, api.ProjectOpen, api.None{})
	return (*RecentProject)(p), err
}

// RelocateProject asks the picker where project id went, keeping its id; nil
// when cancelled. A directory another project holds is an error.
func (c *Client) RelocateProject(ctx context.Context, id string) (*RecentProject, error) {
	p, err := callMethod(ctx, c, api.ProjectRelocate, api.ProjectIDOptions{ID: id})
	return (*RecentProject)(p), err
}

// RelocateProjectTo points project id at dir, a directory on its backend's
// machine, keeping its id. A directory another project holds is an error.
func (c *Client) RelocateProjectTo(ctx context.Context, id, dir string) (*RecentProject, error) {
	p, err := callMethod(ctx, c, api.ProjectRelocateTo, api.RelocateOptions{ID: id, Path: dir})
	return (*RecentProject)(p), err
}

// PathExists reports whether a project directory is still there.
func (c *Client) PathExists(ctx context.Context, path string) (bool, error) {
	return callMethod(ctx, c, api.ProjectExists, api.PathOptions{Path: path})
}

// MissingPaths returns the paths among paths that are gone, each asked of its
// own backend.
func (c *Client) MissingPaths(ctx context.Context, paths []string) ([]string, error) {
	var gone []string
	for _, p := range c.split(paths) {
		got, err := callMethod(ctx, p.client, api.ProjectMissing, api.PathsOptions{Paths: p.keys})
		if err != nil {
			return nil, err
		}
		for _, path := range got {
			gone = append(gone, p.client.key(path))
		}
	}
	return gone, nil
}
