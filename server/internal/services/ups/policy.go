package ups

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/nutclient"
)

// A UPS feeds running machines, and a driver may support any command: only the
// ones listed here ever leave the server. Whatever cuts, restores or schedules
// the output (load.*, shutdown.*, outlet.*, bypass.*, reset.*…) is absent, and
// so is any command this code does not know. test.battery.start.low is absent as
// well: it drains the battery until the UPS says low battery, on which upsmon
// shuts the machines down.
var allowedCommands = map[string]string{
	"beeper.disable":     models.UPSRiskLow,
	"beeper.enable":      models.UPSRiskLow,
	"beeper.mute":        models.UPSRiskLow,
	"beeper.toggle":      models.UPSRiskLow,
	"test.battery.stop":  models.UPSRiskLow,
	"test.battery.start": models.UPSRiskHigh, // its length is up to the driver
	// Seconds on battery: only a worn battery makes it dangerous.
	"test.battery.start.quick": models.UPSRiskMedium,
	"test.battery.start.deep":  models.UPSRiskHigh,
}

func startsBatteryTest(command string) bool { return strings.HasPrefix(command, "test.battery.start") }

// commandRisk returns the risk of a command for a UPS in the given state; ok is
// false for a command that is never sent.
func commandRisk(command string, status flags) (risk string, ok bool) {
	risk, ok = allowedCommands[command]
	if ok && startsBatteryTest(command) && status.has("RB") {
		risk = models.UPSRiskHigh
	}
	return risk, ok
}

// lowRiskVariables change nothing about when the output is fed. Every other
// writable variable is treated as able to.
var lowRiskVariables = map[string]bool{
	"battery.date": true, "battery.date.maintenance": true, "battery.mfr.date": true,
	"ups.beeper.status": true, "ups.contacts": true, "ups.display.language": true, "ups.id": true, "ups.test.interval": true,
}

// variableBlocked refuses the variables that act like a command: they switch an
// outlet, start a countdown to a cut, or reconfigure the driver. upsd compares
// names without case, and so does this.
func variableBlocked(name string) bool {
	n := strings.ToLower(name)
	return strings.HasPrefix(n, "driver.") || strings.HasSuffix(n, ".switch") || strings.Contains(n, ".timer.") ||
		strings.HasSuffix(n, ".ecocontrol") || strings.Contains(n, ".shutdown") && !strings.Contains(n, ".delay.") ||
		strings.Contains(n, "load.off")
}

func variableRisk(name string) string {
	if lowRiskVariables[strings.ToLower(name)] {
		return models.UPSRiskLow
	}
	return models.UPSRiskHigh
}

// maxValueBytes bounds a text for which upsd gives no length.
const maxValueBytes = 255

var plainNumber = regexp.MustCompile(`^-?\d{1,15}(\.\d{1,10})?$`)

var errValueRefused = errors.New("value refused")

// checkValue validates a value against what upsd declares about the variable.
func checkValue(v models.UPSWritable, value string) error {
	number := func(s string) (float64, bool) {
		if !plainNumber.MatchString(s) {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	}
	if len(v.Options) > 0 || len(v.Ranges) > 0 {
		for _, o := range v.Options {
			if o == value {
				return nil
			}
		}
		if n, ok := number(value); ok {
			for _, r := range v.Ranges {
				low, okLow := number(r.Min)
				high, okHigh := number(r.Max)
				if okLow && okHigh && n >= low && n <= high {
					return nil
				}
			}
		}
		return errValueRefused
	}
	switch v.Kind {
	case models.UPSValueNumber:
		if _, ok := number(value); !ok {
			return errValueRefused
		}
		return nil
	case models.UPSValueText:
		limit := maxValueBytes
		if v.MaxLength > 0 {
			limit = min(v.MaxLength, maxValueBytes)
		}
		// upsd loses quotes and backslashes on the way to the driver, and says OK.
		if len(value) > limit || strings.ContainsFunc(value, unicode.IsControl) || strings.ContainsAny(value, "\"\\") {
			return errValueRefused
		}
		return nil
	default: // a list or a range upsd did not give: nothing to check against
		return errValueRefused
	}
}

func valueKind(t nutclient.VarType) string {
	switch {
	case t.Enum:
		return models.UPSValueEnum
	case t.Range:
		return models.UPSValueRange
	case t.Number:
		return models.UPSValueNumber
	default:
		return models.UPSValueText
	}
}
