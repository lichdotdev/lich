package store

import (
	"context"
	"strconv"

	"github.com/lichdotdev/lich/api"
)

// keepLoginsKey is the project setting that has its browser pages keep their
// logins.
const keepLoginsKey = "browser.keepLogins"

// LoginsProject is the project whose saved logins session sessionID's browser
// gets. False for a session in the sandbox, and for one nobody recorded the
// sandbox of yet: those get none.
func (s *Service) LoginsProject(sessionID string) (projectID string, ok bool) {
	if s.SessionSandbox(sessionID) != SessionUnconfined {
		return "", false
	}
	return s.SessionProject(sessionID)
}

// KeepsLogins says whether the project's browser pages keep their logins.
func (s *Service) KeepsLogins(projectID string) bool {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: keepLoginsKey, ProjectID: projectID})
	return err == nil && projectID != globalScope && value == "true"
}

// SetKeepsLogins turns KeepsLogins on or off.
func (s *Service) SetKeepsLogins(projectID string, keep bool) error {
	_, err := s.SetSetting(context.Background(), api.SetSettingOptions{Key: keepLoginsKey, ProjectID: projectID, Value: strconv.FormatBool(keep)})
	return err
}
