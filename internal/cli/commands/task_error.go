package commands

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pirakansa/vorbere/internal/cli/taskrun"
)

func taskNotDefined(name string, knownTasks []string, customConfig bool) error {
	var message strings.Builder
	fmt.Fprintf(&message, "task %q is not defined.", name)
	if suggestion := taskrun.SuggestTask(name, knownTasks); suggestion != "" {
		fmt.Fprintf(&message, "\nDid you mean %q?", suggestion)
	}
	message.WriteString("\nRun `vorbere tasks list` to list available tasks")
	if customConfig {
		message.WriteString(" using the same --config value")
	}
	message.WriteByte('.')
	return errors.New(message.String())
}
