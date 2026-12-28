// Package nuttest is a fake upsd for tests. It listens on the loopback only and
// records every line it receives, so a test can prove what was never sent.
package nuttest

import (
	"bufio"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Var is a variable of a fake device.
type Var struct {
	Value string
	// Writable lists the variable in LIST RW.
	Writable bool
	// Type is what GET TYPE answers after RW, e.g. "STRING:8", "ENUM", "RANGE", "NUMBER".
	Type  string
	Enum  []string
	Range [][2]string
}

// UPS is a fake device.
type UPS struct {
	Description string
	Vars        map[string]Var
	Commands    []string
	// Err, when set, answers every request about the device, e.g. "DATA-STALE".
	Err string
}

// Server is a fake upsd.
type Server struct {
	Host string
	Port int

	ln       net.Listener
	mu       sync.Mutex
	ups      map[string]*UPS
	order    []string
	lines    []string
	user     string
	password string
	readAuth bool
	hang     string
	drop     string
	conns    map[net.Conn]bool
}

// New starts a fake upsd that knows one user, stopped with the test.
func New(t testing.TB) *Server {
	t.Helper()
	s, err := Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s
}

// Start runs a fake upsd on a loopback address.
func Start(addr string) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	tcp := ln.Addr().(*net.TCPAddr)
	if !tcp.IP.IsLoopback() {
		_ = ln.Close()
		return nil, fmt.Errorf("nuttest only listens on the loopback, not on %s", tcp.IP)
	}
	s := &Server{Host: "127.0.0.1", Port: tcp.Port, ln: ln, ups: map[string]*UPS{}, user: "supervisor", password: `s3cret "quoted\`, conns: map[net.Conn]bool{}}
	go s.accept()
	return s, nil
}

// Credentials returns the only user the server accepts for changes.
func (s *Server) Credentials() (user, password string) { return s.user, s.password }

// SetUPS adds or replaces a device.
func (s *Server) SetUPS(name string, u UPS) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, known := s.ups[name]; !known {
		s.order = append(s.order, name)
	}
	s.ups[name] = &u
}

// RemoveUPS forgets a device, as when it leaves ups.conf.
func (s *Server) RemoveUPS(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ups, name)
	s.order = slices.DeleteFunc(s.order, func(n string) bool { return n == name })
}

// SetVar changes the value of a variable.
func (s *Server) SetVar(ups, name, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.ups[ups].Vars[name]
	v.Value = value
	s.ups[ups].Vars[name] = v
}

// Var returns the current value of a variable.
func (s *Server) Var(ups, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ups[ups].Vars[name].Value
}

// SetErr makes a device answer an error to everything; empty restores it.
func (s *Server) SetErr(ups, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ups[ups].Err = code
}

// RequireLoginForReads refuses anonymous reads.
func (s *Server) RequireLoginForReads() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readAuth = true
}

// HangOn stops answering requests that start with prefix.
func (s *Server) HangOn(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hang = prefix
}

// DropOn closes the connection in the middle of the answer to such requests.
func (s *Server) DropOn(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drop = prefix
}

// Lines returns every line received so far.
func (s *Server) Lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.lines)
}

// Received reports whether a line starting with prefix was received.
func (s *Server) Received(prefix string) bool {
	return slices.ContainsFunc(s.Lines(), func(l string) bool { return strings.HasPrefix(l, prefix) })
}

// Stop closes the server and its connections.
func (s *Server) Stop() {
	_ = s.ln.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		_ = c.Close()
	}
}

func (s *Server) accept() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[conn] = true
		s.mu.Unlock()
		go s.serve(conn)
	}
}

type session struct{ user, password string }

func (s *Server) serve(conn net.Conn) {
	defer func() {
		_ = conn.Close()
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
	}()
	var ses session
	in := bufio.NewScanner(conn)
	for in.Scan() {
		line := in.Text()
		s.mu.Lock()
		s.lines = append(s.lines, line)
		hang := s.hang != "" && strings.HasPrefix(line, s.hang)
		drop := s.drop != "" && strings.HasPrefix(line, s.drop)
		answer := s.answer(line, &ses)
		s.mu.Unlock()
		if hang {
			time.Sleep(time.Minute)
			return
		}
		if drop {
			_, _ = conn.Write([]byte(answer[:len(answer)/2]))
			return
		}
		if _, err := conn.Write([]byte(answer)); err != nil || line == "LOGOUT" {
			return
		}
	}
}

func q(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
}

func unq(v string) string {
	v = strings.TrimSuffix(strings.TrimPrefix(v, `"`), `"`)
	return strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(v)
}

func (s *Server) answer(line string, ses *session) string {
	verb, rest, _ := strings.Cut(line, " ")
	granted := ses.user == s.user && ses.password == s.password
	switch verb {
	case "USERNAME":
		ses.user = unq(rest)
		return "OK\n"
	case "PASSWORD":
		// Like upsd: stored, not checked.
		ses.password = unq(rest)
		return "OK\n"
	case "LOGOUT":
		return "OK Goodbye\n"
	case "LIST", "GET":
		if s.readAuth && ses.user == "" {
			return "ERR USERNAME-REQUIRED\n"
		}
		if s.readAuth && !granted {
			return "ERR ACCESS-DENIED\n"
		}
		return s.readAnswer(line, verb, strings.Fields(rest))
	case "INSTCMD", "SET":
		if ses.user == "" {
			return "ERR USERNAME-REQUIRED\n"
		}
		if !granted {
			return "ERR ACCESS-DENIED\n"
		}
		if verb == "SET" {
			return s.set(rest)
		}
		args := strings.Fields(rest)
		u := s.ups[args[0]]
		switch {
		case u == nil:
			return "ERR UNKNOWN-UPS\n"
		case u.Err != "":
			return "ERR " + u.Err + "\n"
		case !slices.Contains(u.Commands, args[1]):
			return "ERR CMD-NOT-SUPPORTED\n"
		}
		return "OK\n"
	default:
		return "ERR UNKNOWN-COMMAND\n"
	}
}

func (s *Server) set(rest string) string {
	parts := strings.SplitN(rest, " ", 4) // VAR ups name "value"
	if len(parts) != 4 || parts[0] != "VAR" {
		return "ERR INVALID-ARGUMENT\n"
	}
	u := s.ups[parts[1]]
	if u == nil {
		return "ERR UNKNOWN-UPS\n"
	}
	v, ok := u.Vars[parts[2]]
	if !ok {
		return "ERR VAR-NOT-SUPPORTED\n"
	}
	if !v.Writable {
		return "ERR READONLY\n"
	}
	v.Value = unq(parts[3])
	u.Vars[parts[2]] = v
	return "OK\n"
}

func (s *Server) readAnswer(line, verb string, args []string) string {
	kind := args[0]
	if verb == "LIST" && kind == "UPS" {
		var b strings.Builder
		for _, n := range s.order {
			fmt.Fprintf(&b, "UPS %s %s\n", n, q(s.ups[n].Description))
		}
		return wrap(line, b.String())
	}
	if len(args) < 2 {
		return "ERR INVALID-ARGUMENT\n"
	}
	u := s.ups[args[1]]
	if u == nil {
		return "ERR UNKNOWN-UPS\n"
	}
	if u.Err != "" {
		return "ERR " + u.Err + "\n"
	}
	var b strings.Builder
	if verb == "LIST" && len(args) == 2 {
		switch kind {
		case "VAR", "RW":
			for _, n := range slices.Sorted(maps.Keys(u.Vars)) {
				if v := u.Vars[n]; kind == "VAR" || v.Writable {
					fmt.Fprintf(&b, "%s %s %s %s\n", kind, args[1], n, q(v.Value))
				}
			}
		case "CMD":
			for _, c := range u.Commands {
				fmt.Fprintf(&b, "CMD %s %s\n", args[1], c)
			}
		default:
			return "ERR INVALID-ARGUMENT\n"
		}
		return wrap(line, b.String())
	}
	if len(args) < 3 {
		return "ERR INVALID-ARGUMENT\n"
	}
	prefix := strings.Join(args, " ")
	if verb == "GET" && kind == "CMDDESC" {
		return prefix + " " + q("Description of "+args[2]) + "\n"
	}
	v, ok := u.Vars[args[2]]
	if !ok {
		return "ERR VAR-NOT-SUPPORTED\n"
	}
	switch verb + kind {
	case "LISTENUM":
		for _, e := range v.Enum {
			fmt.Fprintf(&b, "%s %s\n", prefix, q(e))
		}
		return wrap(line, b.String())
	case "LISTRANGE":
		for _, r := range v.Range {
			fmt.Fprintf(&b, "%s %s %s\n", prefix, q(r[0]), q(r[1]))
		}
		return wrap(line, b.String())
	case "GETTYPE":
		t := v.Type
		if v.Writable {
			t = "RW " + t
		}
		return strings.TrimSpace(prefix+" "+t) + "\n"
	case "GETDESC":
		return prefix + " " + q("Description of "+args[2]) + "\n"
	}
	return "ERR INVALID-ARGUMENT\n"
}

func wrap(request, body string) string {
	return "BEGIN " + request + "\n" + body + "END " + request + "\n"
}
