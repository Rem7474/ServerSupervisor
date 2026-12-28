package models

import "time"

// States of a UPS, from the most to the least urgent to look at.
const (
	UPSStateUnreachable = "unreachable" // no current reading: the last one is shown, dated
	UPSStateLowBattery  = "low_battery" // on battery and nearly empty
	UPSStateOnBattery   = "on_battery"
	UPSStateOff         = "off"    // the UPS does not feed its load
	UPSStateBypass      = "bypass" // fed by the mains without protection
	UPSStateOnline      = "online"
	UPSStateUnknown     = "unknown" // read, but its status says nothing usable
	UPSStatePaused      = "paused"  // its connection is disabled
)

// Why a UPS has a reading or not.
const (
	UPSCommOK          = "ok"
	UPSCommStale       = "stale"       // upsd has no fresh data from the driver
	UPSCommDriver      = "driver"      // the driver is not connected to upsd
	UPSCommRejected    = "rejected"    // upsd refuses to answer about this UPS
	UPSCommMissing     = "missing"     // upsd no longer declares this UPS
	UPSCommUnreachable = "unreachable" // upsd itself does not answer
)

// Events recorded in the history of a UPS.
const (
	UPSEventPowerLost             = "power_lost"
	UPSEventPowerRestored         = "power_restored"
	UPSEventLowBattery            = "low_battery"
	UPSEventLowBatteryCleared     = "low_battery_cleared"
	UPSEventReplaceBattery        = "replace_battery"
	UPSEventReplaceBatteryCleared = "replace_battery_cleared"
	UPSEventOverload              = "overload"
	UPSEventOverloadCleared       = "overload_cleared"
	UPSEventBypass                = "bypass"
	UPSEventBypassCleared         = "bypass_cleared"
	UPSEventForcedShutdown        = "forced_shutdown"
	UPSEventCommLost              = "comm_lost"
	UPSEventCommRestored          = "comm_restored"
)

// UPSConnection is an upsd server, without its password.
type UPSConnection struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Host            string     `json:"host"`
	Port            int        `json:"port"`
	Username        string     `json:"username"`
	HasPassword     bool       `json:"has_password"`
	Enabled         bool       `json:"enabled"`
	PollIntervalSec int        `json:"poll_interval_sec"`
	LastErrorReason string     `json:"last_error_reason"`
	LastError       string     `json:"last_error"`
	LastErrorAt     *time.Time `json:"last_error_at"`
	LastSuccessAt   *time.Time `json:"last_success_at"`
	UPSCount        int        `json:"ups_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// UPSConnectionRequest creates or updates a connection. On update, an empty
// password keeps the stored one and an empty username removes both.
type UPSConnectionRequest struct {
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	Enabled         bool   `json:"enabled"`
	PollIntervalSec int    `json:"poll_interval_sec"`
}

// UPSDetected is a UPS found while testing a connection.
type UPSDetected struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UPSConnectionTest is the outcome of a test. upsd does not check credentials
// before a command needs them, so a success never says that they are right.
type UPSConnectionTest struct {
	Success bool          `json:"success"`
	Reason  string        `json:"reason"`
	Error   string        `json:"error"`
	UPS     []UPSDetected `json:"ups"`
}

// UPSMetrics are the usual measures; null when the UPS does not expose one.
type UPSMetrics struct {
	BatteryCharge  *float64 `json:"battery_charge"`
	RuntimeSec     *float64 `json:"runtime_sec"`
	BatteryVoltage *float64 `json:"battery_voltage"`
	LoadPercent    *float64 `json:"load_percent"`
	InputVoltage   *float64 `json:"input_voltage"`
	OutputVoltage  *float64 `json:"output_voltage"`
	RealPower      *float64 `json:"real_power"`
	Temperature    *float64 `json:"temperature"`
}

// UPSHost is a machine fed by a UPS.
type UPSHost struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// UPS is a UPS and its last reading.
type UPS struct {
	ID             string `json:"id"`
	ConnectionID   string `json:"connection_id"`
	ConnectionName string `json:"connection_name"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Manufacturer   string `json:"manufacturer"`
	Model          string `json:"model"`
	State          string `json:"state"`
	CommState      string `json:"comm_state"`
	// Flags are the words of ups.status (OL, OB, LB, RB, CHRG…), as received.
	Flags               []string   `json:"flags"`
	Alarm               string     `json:"alarm"`
	Metrics             UPSMetrics `json:"metrics"`
	OnBatterySince      *time.Time `json:"on_battery_since"`
	LowBatterySince     *time.Time `json:"low_battery_since"`
	ReplaceBatterySince *time.Time `json:"replace_battery_since"`
	CommLostSince       *time.Time `json:"comm_lost_since"`
	// LastOKAt dates the values shown; null while they are current.
	LastOKAt *time.Time `json:"last_ok_at"`
	Hosts    []UPSHost  `json:"hosts"`
}

// UPSVariable is one raw NUT variable.
type UPSVariable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// UPSDetail is a UPS with everything it exposes.
type UPSDetail struct {
	UPS       `tstype:",extends"`
	Variables []UPSVariable `json:"variables"`
}

// UPSEvent is one line of a UPS history.
type UPSEvent struct {
	ID            int64     `json:"id"`
	Type          string    `json:"type"`
	OccurredAt    time.Time `json:"occurred_at"`
	DurationSec   *int64    `json:"duration_sec"`
	BatteryCharge *float64  `json:"battery_charge"`
	RuntimeSec    *float64  `json:"runtime_sec"`
	Username      string    `json:"username"`
	Detail        string    `json:"detail"`
}

// UPSHistoryPoint is the average of the readings of one time slice.
type UPSHistoryPoint struct {
	Timestamp  time.Time `json:"timestamp"`
	UPSMetrics `tstype:",extends"`
	OnBattery  bool `json:"on_battery"`
}

// UPSHistory is a curve. A slice without any reading is absent, so a hole in
// the points is a hole in the supervision.
type UPSHistory struct {
	BucketSec int               `json:"bucket_sec"`
	Points    []UPSHistoryPoint `json:"points"`
}

// UPSHostsRequest replaces the machines fed by a UPS.
type UPSHostsRequest struct {
	HostIDs []string `json:"host_ids"`
}

// How much harm a change can do to the machines a UPS feeds.
const (
	UPSRiskLow    = "low"
	UPSRiskMedium = "medium"
	UPSRiskHigh   = "high"
)

// What a writable variable accepts.
const (
	UPSValueEnum   = "enum"
	UPSValueRange  = "range"
	UPSValueNumber = "number"
	UPSValueText   = "text"
)

// UPSControls is what an administrator can ask of a UPS.
type UPSControls struct {
	// CanWrite is false while the connection has no NUT user.
	CanWrite  bool          `json:"can_write"`
	Commands  []UPSCommand  `json:"commands"`
	Variables []UPSWritable `json:"variables"`
	// Blocked names what the UPS supports and ServerSupervisor never sends.
	Blocked []string `json:"blocked"`
}

type UPSCommand struct {
	Name string `json:"name"`
	Risk string `json:"risk"`
}

type UPSRange struct {
	Min string `json:"min"`
	Max string `json:"max"`
}

// UPSWritable is a variable that can be changed, with the values it accepts.
type UPSWritable struct {
	Name        string     `json:"name"`
	Value       string     `json:"value"`
	Description string     `json:"description"`
	Risk        string     `json:"risk"`
	Kind        string     `json:"kind"`
	Options     []string   `json:"options"`
	Ranges      []UPSRange `json:"ranges"`
	// MaxLength is 0 when upsd gives none.
	MaxLength int `json:"max_length"`
}

type UPSCommandRequest struct {
	Command string `json:"command" binding:"required"`
	// AcknowledgeRisk is required for anything above a low risk.
	AcknowledgeRisk bool `json:"acknowledge_risk"`
}

type UPSVariableRequest struct {
	Name            string `json:"name" binding:"required"`
	Value           string `json:"value"`
	AcknowledgeRisk bool   `json:"acknowledge_risk"`
}
