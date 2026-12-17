package bots

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// CreateOwnChannel is an agent opening a channel in its own project, checked
// as the window's New channel checks one.
func (s *Service) CreateOwnChannel(ctx context.Context, o api.CreateOwnChannelOptions) (api.Channel, error) {
	member, _, err := s.speaker(o.From)
	if err != nil {
		return api.Channel{}, err
	}
	if member, err = s.routineBot(member); err != nil {
		return api.Channel{}, err
	}
	project, ok := s.store.SessionProject(member)
	if !ok {
		return api.Channel{}, fmt.Errorf("no session %q", member)
	}
	candidates, err := s.candidates(project)
	if err != nil {
		return api.Channel{}, err
	}
	named, err := resolveAll(candidates, o.Members)
	if err != nil {
		return api.Channel{}, err
	}
	members := named
	if !o.StayOut && !slices.Contains(members, member) {
		members = append(members, member)
	}
	first := ""
	switch {
	case o.First != "":
		if first, err = resolve(candidates, o.First); err != nil {
			return api.Channel{}, err
		}
	case len(named) > 0:
		first = named[0]
	case len(members) > 0:
		first = members[0]
	}
	save := api.SaveChannelOptions{ProjectID: project, Name: o.Name, Topic: strings.TrimSpace(o.Topic), First: first, Members: members}
	if err := s.checkOwn(save); err != nil {
		return api.Channel{}, err
	}
	return s.SaveChannel(ctx, save)
}

// routineBot is the bot whose routine runs in session id, or id itself.
func (s *Service) routineBot(id string) (string, error) {
	routines, err := s.store.Routines()
	if err != nil {
		return "", err
	}
	for _, r := range routines {
		if r.Seat == id {
			return r.SessionID, nil
		}
	}
	return id, nil
}

// EditOwnChannel is a member changing its channel: what o names changes and
// the rest stays.
func (s *Service) EditOwnChannel(ctx context.Context, o api.EditOwnChannelOptions) (api.Channel, error) {
	c, err := s.memberChannel(o.From, o.Channel)
	if err != nil {
		return api.Channel{}, err
	}
	candidates, err := s.candidates(c.ProjectID)
	if err != nil {
		return api.Channel{}, err
	}
	add, err := resolveAll(candidates, o.Add)
	if err != nil {
		return api.Channel{}, err
	}
	remove, err := resolveAll(candidates, o.Remove)
	if err != nil {
		return api.Channel{}, err
	}
	save := api.SaveChannelOptions{ID: c.ID, ProjectID: c.ProjectID, Name: c.Name, Topic: c.Topic}
	for _, m := range c.Members {
		save.Members = append(save.Members, m.SessionID)
	}
	for _, id := range add {
		if !slices.Contains(save.Members, id) {
			save.Members = append(save.Members, id)
		}
	}
	save.Members = slices.DeleteFunc(save.Members, func(id string) bool { return slices.Contains(remove, id) })
	if o.Name != nil {
		save.Name = *o.Name
	}
	if o.Topic != nil {
		save.Topic = strings.TrimSpace(*o.Topic)
	}
	if o.First != nil && *o.First != "" {
		if save.First, err = resolve(candidates, *o.First); err != nil {
			return api.Channel{}, err
		}
	}
	if err := s.checkOwn(save); err != nil {
		return api.Channel{}, err
	}
	return s.SaveChannel(ctx, save)
}

// checkOwn is what the window checks before it saves a channel and
// SaveChannel leaves to it: a member at least, and a name no other channel of
// the project has.
func (s *Service) checkOwn(o api.SaveChannelOptions) error {
	if len(o.Members) == 0 {
		return errors.New("a channel needs at least one member")
	}
	name := strings.TrimPrefix(strings.TrimSpace(o.Name), "#")
	chans, err := s.store.Channels()
	if err != nil {
		return err
	}
	for _, c := range chans {
		if c.ProjectID == o.ProjectID && c.ID != o.ID && strings.EqualFold(c.Name, name) {
			return fmt.Errorf("the project already has a channel #%s", c.Name)
		}
	}
	return nil
}

// candidates are the sessions of project a channel can hold, as the window
// lists them: its bots, no shell.
func (s *Service) candidates(project string) ([]api.Session, error) {
	projects, err := s.store.LoadState(context.Background(), api.None{})
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(projects, func(p api.Project) bool { return p.ID == project })
	if i < 0 {
		return nil, fmt.Errorf("no open project %q", project)
	}
	var out []api.Session
	for _, sess := range projects[i].Sessions {
		_, isBot, err := s.store.Bot(sess.ID)
		if err != nil {
			return nil, err
		}
		if isBot && sess.Kind != "shell" {
			out = append(out, sess)
		}
	}
	return out, nil
}

func resolveAll(candidates []api.Session, targets []string) ([]string, error) {
	ids := make([]string, 0, len(targets))
	for _, t := range targets {
		id, err := resolve(candidates, t)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// resolve names one session by id, else by label in any case, as
// send_to_session does: a label two sessions share is refused, never guessed.
func resolve(candidates []api.Session, target string) (string, error) {
	target = strings.TrimPrefix(strings.TrimSpace(target), "@")
	if i := slices.IndexFunc(candidates, func(c api.Session) bool { return c.ID == target }); i >= 0 {
		return candidates[i].ID, nil
	}
	var ids []string
	for _, c := range candidates {
		if strings.EqualFold(c.Label, target) {
			ids = append(ids, c.ID)
		}
	}
	switch len(ids) {
	case 1:
		return ids[0], nil
	case 0:
		labels := make([]string, 0, len(candidates))
		for _, c := range candidates {
			labels = append(labels, strconv.Quote(c.Label))
		}
		return "", fmt.Errorf("no bot %q in this project: only bots can be a channel's members, and a session becomes one when it gets a role. The project's bots: %s", target, strings.Join(labels, ", "))
	default:
		return "", fmt.Errorf("%q names %d sessions (%s): name one by its id", target, len(ids), strings.Join(ids, ", "))
	}
}
