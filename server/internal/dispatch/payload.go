package dispatch

import (
	"encoding/json"
	"regexp"

	"github.com/serversupervisor/server/internal/apperr"
)

// taskEnvName is the only shape of variable a command may add to a host-side
// task. Names such as BASH_ENV, LD_PRELOAD or PATH make the task's interpreter
// run something else than what tasks.yaml declares.
var taskEnvName = regexp.MustCompile(`^SS_[A-Z0-9_]{1,64}$`)

// ValidatePayload rejects a command payload whose env holds a variable outside
// the SS_ namespace. An empty payload is valid.
func ValidatePayload(payload string) error {
	if payload == "" {
		return nil
	}
	var p struct {
		Env map[string]json.RawMessage `json:"env"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return apperr.Validation("invalid payload: must be a JSON object").I18n(apperr.CodeCommandPayloadInvalid, nil)
	}
	for name := range p.Env {
		if !taskEnvName.MatchString(name) {
			return apperr.Validation("invalid payload: env variable names must match SS_[A-Z0-9_]+").I18n(apperr.CodeCommandEnvNameInvalid, nil)
		}
	}
	return nil
}
