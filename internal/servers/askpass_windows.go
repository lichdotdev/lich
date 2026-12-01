package servers

import "errors"

// askpassProgram refuses: a connection rides one ssh master (ControlMaster),
// which the OpenSSH Windows ships does not have.
func askpassProgram(string, string) (string, error) {
	return "", errors.New("remote servers need ssh connection sharing (ControlMaster), which the OpenSSH that ships with Windows does not have")
}
