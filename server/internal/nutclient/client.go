// Package nutclient speaks the Network UPS Tools protocol to an upsd server
// (line-based TCP, port 3493).
//
// Two protocol commands are deliberately absent. LOGIN counts its sender as a
// machine fed by the UPS: during a real shutdown, the primary upsmon would wait
// for a client that never shuts down. FSD forces that shutdown. Extinguishing
// machines is upsmon's job, never this client's.
package nutclient

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultPort is the port registered for upsd.
	DefaultPort = 3493
	// DefaultTimeout bounds a whole session, connection included.
	DefaultTimeout = 10 * time.Second

	// An answer beyond these bounds does not come from upsd.
	maxLineBytes = 8 * 1024
	maxListLines = 4096
)

// Config says how to reach an upsd server.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	// Timeout bounds the whole session; zero means DefaultTimeout.
	Timeout time.Duration
}

// Client is one session with an upsd server. It is not safe for concurrent use.
type Client struct {
	cfg           Config
	conn          net.Conn
	r             *bufio.Reader
	authenticated bool
}

// UPS is a device declared in upsd's ups.conf.
type UPS struct {
	Name        string
	Description string
}

// VarType describes a variable as upsd declares it.
type VarType struct {
	Writable bool
	Enum     bool
	Range    bool
	Number   bool
	// MaxLen is the longest text accepted, 0 when upsd gives none.
	MaxLen int
}

// Range is one interval accepted by a variable.
type Range struct{ Min, Max string }

// Dial opens a session. Nothing is sent: the credentials only travel when a
// request needs them.
func Dial(ctx context.Context, cfg Config) (*Client, error) {
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	deadline := time.Now().Add(cfg.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return nil, fmt.Errorf("connect to upsd: %w", err)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("connect to upsd: %w", err)
	}
	return &Client{cfg: cfg, conn: conn, r: bufio.NewReaderSize(conn, maxLineBytes)}, nil
}

// Close says goodbye and closes the connection.
func (c *Client) Close() {
	_, _ = c.conn.Write([]byte("LOGOUT\n"))
	_ = c.conn.Close()
}

// ListUPS returns the devices served by upsd.
func (c *Client) ListUPS() ([]UPS, error) {
	rows, err := c.list("UPS")
	if err != nil {
		return nil, err
	}
	out := make([]UPS, 0, len(rows))
	for _, row := range rows {
		if len(row) < 1 {
			return nil, protocolError("incomplete UPS line")
		}
		u := UPS{Name: row[0]}
		if len(row) > 1 && row[1] != "Unavailable" {
			u.Description = row[1]
		}
		out = append(out, u)
	}
	return out, nil
}

// ListVars returns every variable of a device.
func (c *Client) ListVars(ups string) (map[string]string, error) { return c.pairs("VAR", ups) }

// ListWritable returns the variables of a device that upsd declares writable.
func (c *Client) ListWritable(ups string) (map[string]string, error) { return c.pairs("RW", ups) }

// ListCommands returns the instant commands a device supports.
func (c *Client) ListCommands(ups string) ([]string, error) {
	rows, err := c.list("CMD", ups)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if len(row) != 1 {
			return nil, protocolError("unexpected CMD line")
		}
		out = append(out, row[0])
	}
	return out, nil
}

// ListEnum returns the values accepted by an enumerated variable.
func (c *Client) ListEnum(ups, name string) ([]string, error) {
	rows, err := c.list("ENUM", ups, name)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if len(row) != 1 {
			return nil, protocolError("unexpected ENUM line")
		}
		out = append(out, row[0])
	}
	return out, nil
}

// ListRange returns the intervals accepted by a variable.
func (c *Client) ListRange(ups, name string) ([]Range, error) {
	rows, err := c.list("RANGE", ups, name)
	if err != nil {
		return nil, err
	}
	out := make([]Range, 0, len(rows))
	for _, row := range rows {
		if len(row) != 2 {
			return nil, protocolError("unexpected RANGE line")
		}
		out = append(out, Range{Min: row[0], Max: row[1]})
	}
	return out, nil
}

// Type returns how upsd declares a variable.
func (c *Client) Type(ups, name string) (VarType, error) {
	words, err := c.get("TYPE", ups, name)
	if err != nil {
		return VarType{}, err
	}
	var t VarType
	for _, w := range words {
		switch {
		case w == "RW":
			t.Writable = true
		case w == "ENUM":
			t.Enum = true
		case w == "RANGE":
			t.Range = true
		case w == "NUMBER":
			t.Number = true
		case strings.HasPrefix(w, "STRING:"):
			if n, err := strconv.Atoi(strings.TrimPrefix(w, "STRING:")); err == nil && n > 0 {
				t.MaxLen = n
			}
		}
	}
	return t, nil
}

// VarDescription returns upsd's description of a variable, empty when it has none.
func (c *Client) VarDescription(ups, name string) (string, error) {
	return c.description("DESC", ups, name)
}

// CommandDescription returns upsd's description of a command, empty when it has none.
func (c *Client) CommandDescription(ups, name string) (string, error) {
	return c.description("CMDDESC", ups, name)
}

func (c *Client) description(kind, ups, name string) (string, error) {
	words, err := c.get(kind, ups, name)
	if err != nil || len(words) == 0 || words[0] == "Unavailable" || words[0] == "Description unavailable" {
		return "", err
	}
	return words[0], nil
}

// InstantCommand asks upsd to run a command on a device. A nil error means that
// upsd forwarded the request to the driver, not that the UPS carried it out.
// Deciding which commands may be sent is the caller's responsibility.
func (c *Client) InstantCommand(ups, command string) error {
	return c.act("INSTCMD", ups, command)
}

// SetVar asks upsd to change a writable variable, with the same meaning of a nil
// error as InstantCommand.
func (c *Client) SetVar(ups, name, value string) error {
	if err := checkText(value); err != nil {
		return err
	}
	if err := checkNames(ups, name); err != nil {
		return err
	}
	return c.send("SET VAR " + ups + " " + name + " " + quote(value))
}

func (c *Client) act(verb string, names ...string) error {
	if err := checkNames(names...); err != nil {
		return err
	}
	return c.send(verb + " " + strings.Join(names, " "))
}

// send authenticates, then sends one request that changes something. Once the
// request left, a missing answer says nothing about what the UPS did.
func (c *Client) send(line string) error {
	if err := c.authenticate(); err != nil {
		return err
	}
	if err := c.write(line); err != nil {
		return &UncertainError{err: err}
	}
	answer, err := c.readLine()
	if err != nil {
		return &UncertainError{err: err}
	}
	if err := answerError(answer); err != nil {
		return err
	}
	if answer != "OK" && !strings.HasPrefix(answer, "OK ") {
		return &UncertainError{err: protocolError("unexpected answer")}
	}
	return nil
}

// authenticate sends the credentials once. upsd stores them without checking
// them: a wrong password only shows up as ACCESS-DENIED on the next request.
func (c *Client) authenticate() error {
	if c.authenticated {
		return nil
	}
	if c.cfg.Username == "" || c.cfg.Password == "" {
		return ErrNoCredentials
	}
	for _, step := range []struct{ verb, value string }{{"USERNAME", c.cfg.Username}, {"PASSWORD", c.cfg.Password}} {
		// The error names the step, never the value.
		if err := checkText(step.value); err != nil {
			return fmt.Errorf("%s: %w", strings.ToLower(step.verb), err)
		}
		if err := c.write(step.verb + " " + quote(step.value)); err != nil {
			return err
		}
		answer, err := c.readLine()
		if err != nil {
			return err
		}
		if err := answerError(answer); err != nil {
			return err
		}
	}
	c.authenticated = true
	return nil
}

// read runs a request that changes nothing. Reads are anonymous unless the
// server asks for credentials.
func (c *Client) read(line string) (string, error) {
	for {
		if err := c.write(line); err != nil {
			return "", err
		}
		answer, err := c.readLine()
		if err != nil {
			return "", err
		}
		err = answerError(answer)
		var se *ServerError
		if errors.As(err, &se) && (se.Code == "USERNAME-REQUIRED" || se.Code == "PASSWORD-REQUIRED") && !c.authenticated {
			if err := c.authenticate(); err != nil {
				return "", err
			}
			continue
		}
		return answer, err
	}
}

func (c *Client) get(kind string, names ...string) ([]string, error) {
	if err := checkNames(names...); err != nil {
		return nil, err
	}
	answer, err := c.read("GET " + kind + " " + strings.Join(names, " "))
	if err != nil {
		return nil, err
	}
	return payload(answer, kind, names)
}

func (c *Client) pairs(kind, ups string) (map[string]string, error) {
	rows, err := c.list(kind, ups)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		if len(row) != 2 {
			return nil, protocolError("unexpected " + kind + " line")
		}
		out[row[0]] = row[1]
	}
	return out, nil
}

// list runs LIST <kind> <names...> and returns the words after that prefix.
func (c *Client) list(kind string, names ...string) ([][]string, error) {
	if err := checkNames(names...); err != nil {
		return nil, err
	}
	subject := strings.Join(append([]string{"LIST", kind}, names...), " ")
	answer, err := c.read(subject)
	if err != nil {
		return nil, err
	}
	if answer != "BEGIN "+subject {
		return nil, protocolError("unexpected answer")
	}
	var rows [][]string
	for range maxListLines {
		line, err := c.readLine()
		if err != nil {
			return nil, err
		}
		if line == "END "+subject {
			return rows, nil
		}
		if err := answerError(line); err != nil {
			return nil, err
		}
		words, err := payload(line, kind, names)
		if err != nil {
			return nil, err
		}
		rows = append(rows, words)
	}
	return nil, protocolError("list too long")
}

// payload checks that line starts with kind and names, and returns the rest.
func payload(line, kind string, names []string) ([]string, error) {
	words, err := split(line)
	if err != nil {
		return nil, err
	}
	if len(words) < 1+len(names) || words[0] != kind {
		return nil, protocolError("unexpected answer")
	}
	for i, n := range names {
		if words[1+i] != n {
			return nil, protocolError("answer about something else")
		}
	}
	return words[1+len(names):], nil
}

func (c *Client) write(line string) error {
	if _, err := c.conn.Write([]byte(line + "\n")); err != nil {
		return fmt.Errorf("write to upsd: %w", err)
	}
	return nil
}

func (c *Client) readLine() (string, error) {
	raw, err := c.r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return "", protocolError("line too long")
	}
	if err != nil {
		return "", fmt.Errorf("read from upsd: %w", err)
	}
	return strings.TrimRight(string(raw), "\r\n"), nil
}
