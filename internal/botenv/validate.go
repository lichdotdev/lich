package botenv

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

// validate refuses what cannot be a variable. The name is not repeated in the
// error, which is logged: it may be a key pasted in its place.
func validate(name, description, value string) error {
	switch api.BotEnvNameRefusal(name, nil) {
	case api.BotEnvNameInvalid:
		return fmt.Errorf("a variable's name takes letters, digits and _, does not start with a digit and has at most %d characters", api.BotEnvNameMax)
	case api.BotEnvNameReserved:
		return errors.New("that name is reserved: lich, the system or the agent itself sets it")
	}
	switch {
	case utf8.RuneCountInString(description) > api.BotEnvDescriptionMax:
		return fmt.Errorf("a variable's description takes at most %d characters", api.BotEnvDescriptionMax)
	case strings.ContainsFunc(description, unicode.IsControl):
		return errors.New("a variable's description is one line")
	case len(value) > api.BotEnvValueMax:
		return fmt.Errorf("a variable's value takes at most %d bytes", api.BotEnvValueMax)
	case strings.ContainsRune(value, 0):
		return errors.New("a variable's value cannot hold a NUL byte")
	}
	return nil
}
