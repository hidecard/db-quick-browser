// Package sshtunnel opens an SSH connection and forwards a local
// 127.0.0.1 listener through it to the database host:port, so the
// MySQL/PostgreSQL drivers can connect to the local end exactly as if
// the database were local. The tunnel's lifetime is tied to the
// session: Disconnect closes the listener, forwarded connections and
// the SSH client.
//
// Host-key verification uses ~/.ssh/known_hosts (OpenSSH format,
// hashed entries included):
//   - "strict": the host key must already be in known_hosts and match.
//   - "accept-new" (default): an unknown host key is appended to
//     known_hosts on first use (trust on first use, like OpenSSH
//     StrictHostKeyChecking=accept-new); a changed key is rejected.
//
// Authentication is by private-key file and/or password (password
// also answers keyboard-interactive prompts). Passphrase-protected
// key files are supported: the passphrase arrives via
// Config.KeyPassphrase (resolved by the caller from the secrets
// store — it is never persisted or logged here) and decrypts the
// key with ssh.ParsePrivateKeyWithPassphrase. A missing or wrong
// passphrase is a clear, named error.
package sshtunnel

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"dbquickbrowser/internal/model"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Host-key policies.
const (
	PolicyStrict    = "strict"
	PolicyAcceptNew = "accept-new"
)

// Config describes one tunnel. RemoteHost/RemotePort is the database
// endpoint as seen from the SSH server (often "127.0.0.1" on the
// server itself, or a private-network address).
type Config struct {
	Host           string
	Port           int // SSH port, default 22
	User           string
	KeyPath        string // optional private-key file (~ expanded)
	KeyPassphrase  string // optional passphrase for an encrypted KeyPath; never logged or persisted here
	Password       string // optional; never logged or persisted here
	HostKeyPolicy  string // strict | accept-new (default accept-new)
	KnownHostsPath string // default ~/.ssh/known_hosts
	Timeout        time.Duration
	RemoteHost     string
	RemotePort     int
}

// Normalize fills defaults in place.
func (c *Config) Normalize() {
	c.Host = strings.TrimSpace(c.Host)
	c.User = strings.TrimSpace(c.User)
	c.KeyPath = strings.TrimSpace(c.KeyPath)
	c.RemoteHost = strings.TrimSpace(c.RemoteHost)
	if c.Port <= 0 {
		c.Port = 22
	}
	if c.HostKeyPolicy == "" {
		c.HostKeyPolicy = PolicyAcceptNew
	}
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Second
	}
	if c.KnownHostsPath == "" {
		if home, err := os.UserHomeDir(); err == nil {
			c.KnownHostsPath = filepath.Join(home, ".ssh", "known_hosts")
		}
	}
}

// Validate checks the config without touching the network. Errors are
// model.AppError with human-readable messages for the UI.
func (c Config) Validate() error {
	c.Normalize()
	switch {
	case c.Host == "":
		return model.NewError("invalid_ssh", "SSH host is required when the SSH tunnel is enabled", "", false)
	case c.User == "":
		return model.NewError("invalid_ssh", "SSH user is required when the SSH tunnel is enabled", "", false)
	case c.Port < 1 || c.Port > 65535:
		return model.NewError("invalid_ssh", fmt.Sprintf("SSH port %d is out of range (1-65535)", c.Port), "", false)
	case c.RemoteHost == "":
		return model.NewError("invalid_ssh", "Database host is required for the SSH tunnel target", "", false)
	case c.RemotePort < 1 || c.RemotePort > 65535:
		return model.NewError("invalid_ssh", fmt.Sprintf("Database port %d is out of range (1-65535)", c.RemotePort), "", false)
	case c.HostKeyPolicy != PolicyStrict && c.HostKeyPolicy != PolicyAcceptNew:
		return model.NewError("invalid_ssh",
			"Unknown SSH host-key policy: "+c.HostKeyPolicy+" (use strict or accept-new)", "", false)
	case c.KeyPath == "" && c.Password == "":
		return model.NewError("invalid_ssh",
			"SSH needs a key file or a password — set one of them", "", false)
	case c.KeyPassphrase != "" && c.KeyPath == "":
		return model.NewError("invalid_ssh",
			"SSH key passphrase is set but no key file is chosen — set the key file or clear the passphrase", "", false)
	}
	return nil
}

// ConfigFromProfile builds a tunnel config from a profile.
// sshPassword and keyPassphrase are the resolved secrets (transient
// input or secrets store); the database endpoint defaults match the
// drivers (mysql 3306, postgres 5432, sqlserver 1433, oracle 1521, host
// 127.0.0.1 as seen from the SSH server).
func ConfigFromProfile(p model.Profile, sshPassword, keyPassphrase string) Config {
	remotePort := p.Port
	if remotePort <= 0 {
		switch {
		case strings.EqualFold(p.Driver, "mysql"):
			remotePort = 3306
		case strings.EqualFold(p.Driver, "sqlserver"):
			remotePort = 1433
		case strings.EqualFold(p.Driver, "oracle"):
			remotePort = 1521
		default:
			remotePort = 5432
		}
	}
	remoteHost := strings.TrimSpace(p.Host)
	if remoteHost == "" {
		remoteHost = "127.0.0.1"
	}
	timeout := time.Duration(p.ConnectTimeoutSec) * time.Second
	return Config{
		Host: p.SSHHost, Port: p.SSHPort, User: p.SSHUser,
		KeyPath: p.SSHKeyPath, KeyPassphrase: keyPassphrase, Password: sshPassword,
		HostKeyPolicy: p.SSHHostKeyPolicy, Timeout: timeout,
		RemoteHost: remoteHost, RemotePort: remotePort,
	}
}

// Tunnel is a live forwarded listener. Close is idempotent.
type Tunnel struct {
	listener net.Listener
	client   *ssh.Client
	remote   string

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
	done   chan struct{}
	once   sync.Once
}

// LocalPort is the 127.0.0.1 port the database driver should dial.
func (t *Tunnel) LocalPort() int {
	return t.listener.Addr().(*net.TCPAddr).Port
}

// LocalAddr is "127.0.0.1:<port>".
func (t *Tunnel) LocalAddr() string { return t.listener.Addr().String() }

// Close shuts the listener, every forwarded connection and the SSH
// client. Safe to call more than once.
func (t *Tunnel) Close() error {
	var err error
	t.once.Do(func() {
		close(t.done)
		err = t.listener.Close()
		t.mu.Lock()
		t.closed = true
		for conn := range t.conns {
			conn.Close()
		}
		t.mu.Unlock()
		if cerr := t.client.Close(); err == nil {
			err = cerr
		}
	})
	return err
}

func (t *Tunnel) track(conn net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	t.conns[conn] = struct{}{}
	return true
}

func (t *Tunnel) untrack(conn net.Conn) {
	t.mu.Lock()
	delete(t.conns, conn)
	t.mu.Unlock()
}

// Dial connects to the SSH server, verifies the host key, and starts
// forwarding 127.0.0.1:0 -> RemoteHost:RemotePort. The caller owns
// the returned Tunnel and must Close it (session Disconnect does).
func Dial(cfg Config) (*Tunnel, error) {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	auth, err := authMethods(cfg)
	if err != nil {
		return nil, err
	}
	callback, err := hostKeyCallback(cfg)
	if err != nil {
		return nil, err
	}
	sshCfg := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            auth,
		HostKeyCallback: callback,
		Timeout:         cfg.Timeout,
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	tcpConn, err := net.DialTimeout("tcp", addr, cfg.Timeout)
	if err != nil {
		return nil, model.NewError("ssh_connect_failed",
			"Could not reach the SSH server — check the SSH host, port and network/VPN",
			err.Error(), true)
	}
	// Bound the handshake (including host-key verification and auth)
	// by the same timeout; clear the deadline once connected.
	_ = tcpConn.SetDeadline(time.Now().Add(cfg.Timeout))
	sshConn, chans, reqs, err := ssh.NewClientConn(tcpConn, addr, sshCfg)
	if err != nil {
		tcpConn.Close()
		return nil, mapHandshakeError(cfg, err)
	}
	_ = tcpConn.SetDeadline(time.Time{})
	client := ssh.NewClient(sshConn, chans, reqs)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		client.Close()
		return nil, model.NewError("ssh_connect_failed",
			"Could not open the local tunnel port", err.Error(), true)
	}
	t := &Tunnel{
		listener: listener, client: client,
		remote: net.JoinHostPort(cfg.RemoteHost, strconv.Itoa(cfg.RemotePort)),
		conns:  map[net.Conn]struct{}{},
		done:   make(chan struct{}),
	}
	go t.acceptLoop()
	go t.keepalive()
	return t, nil
}

func mapHandshakeError(cfg Config, err error) error {
	// Host-key failures from our callback already carry a clear
	// AppError; x/crypto wraps callback errors, so look inside.
	var appErr *model.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "unable to authenticate"),
		strings.Contains(lower, "no supported methods remain"),
		strings.Contains(lower, "permission denied"):
		return model.NewError("ssh_auth_failed",
			"SSH login failed — check the SSH user, key file and password", msg, false)
	case strings.Contains(lower, "timeout"), strings.Contains(lower, "deadline"):
		return model.NewError("ssh_connect_timeout",
			"SSH connection timed out — check the SSH host, port and network/VPN", msg, true)
	default:
		return model.NewError("ssh_connect_failed",
			"SSH connection failed", msg, true)
	}
}

func (t *Tunnel) acceptLoop() {
	for {
		local, err := t.listener.Accept()
		if err != nil {
			return // listener closed (Close) or unrecoverable
		}
		if !t.track(local) {
			local.Close()
			return
		}
		go t.forward(local)
	}
}

func (t *Tunnel) forward(local net.Conn) {
	defer func() {
		t.untrack(local)
		local.Close()
	}()
	remote, err := t.client.Dial("tcp", t.remote)
	if err != nil {
		return
	}
	if !t.track(remote) {
		remote.Close()
		return
	}
	defer func() {
		t.untrack(remote)
		remote.Close()
	}()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(remote, local); done <- struct{}{} }()
	go func() { _, _ = io.Copy(local, remote); done <- struct{}{} }()
	<-done
	// One direction ended: closing both ends unblocks the other copy.
	local.Close()
	remote.Close()
	<-done
}

// keepalive sends an OpenSSH keepalive every 30s so NAT/firewall idle
// timeouts do not silently kill a long-lived session's tunnel.
func (t *Tunnel) keepalive() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-t.done:
			return
		case <-ticker.C:
			_, _, _ = t.client.SendRequest("keepalive@openssh.com", true, nil)
		}
	}
}

// authMethods builds key (first) and password auth. An encrypted
// key without (or with a wrong) passphrase is a clear, named error.
func authMethods(cfg Config) ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod
	if cfg.KeyPath != "" {
		signer, err := loadKey(cfg.KeyPath, cfg.KeyPassphrase)
		if err != nil {
			return nil, err
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if cfg.Password != "" {
		password := cfg.Password
		methods = append(methods, ssh.Password(password))
		// Many servers only offer keyboard-interactive; answer every
		// prompt with the same password.
		methods = append(methods, ssh.KeyboardInteractive(
			func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = password
				}
				return answers, nil
			}))
	}
	return methods, nil
}

// loadKey reads and parses a private-key file. An encrypted key
// needs passphrase: missing -> ssh_key_passphrase, wrong ->
// ssh_key_passphrase_wrong. The passphrase itself never appears in
// an error message or detail.
func loadKey(path, passphrase string) (ssh.Signer, error) {
	expanded := expandHome(path)
	pem, err := os.ReadFile(expanded)
	if err != nil {
		return nil, model.NewError("ssh_key_unreadable",
			"Could not read the SSH key file — check the path", err.Error(), false)
	}
	signer, err := ssh.ParsePrivateKey(pem)
	if err == nil {
		return signer, nil // unencrypted (a stray passphrase is ignored)
	}
	var passphraseErr *ssh.PassphraseMissingError
	if !errors.As(err, &passphraseErr) {
		return nil, model.NewError("ssh_key_invalid",
			"The SSH key file is not a valid private key", err.Error(), false)
	}
	if passphrase == "" {
		return nil, model.NewError("ssh_key_passphrase",
			"The SSH key file is passphrase-protected — enter its passphrase in the profile (it is stored in the OS keyring / encrypted secret store, never in app.db)",
			expanded, false)
	}
	signer, err = ssh.ParsePrivateKeyWithPassphrase(pem, []byte(passphrase))
	if err != nil {
		return nil, model.NewError("ssh_key_passphrase_wrong",
			"The SSH key passphrase is incorrect — check it and try again",
			expanded, false)
	}
	return signer, nil
}

// InspectKey reports whether a key file exists, parses, and is
// passphrase-protected, without returning any key material. It
// backs the profile form's "show passphrase field" decision.
func InspectKey(path string) model.SSHKeyInfo {
	info := model.SSHKeyInfo{Path: strings.TrimSpace(path)}
	if info.Path == "" {
		info.Message = "No SSH key file chosen"
		return info
	}
	expanded := expandHome(info.Path)
	pem, err := os.ReadFile(expanded)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			info.Message = "SSH key file not found — check the path"
		} else {
			info.Exists = true
			info.Message = "Could not read the SSH key file — check the path and permissions"
		}
		return info
	}
	info.Exists = true
	if _, err := ssh.ParsePrivateKey(pem); err == nil {
		info.Valid = true
		info.Message = "Unencrypted private key"
		return info
	} else {
		var passphraseErr *ssh.PassphraseMissingError
		if errors.As(err, &passphraseErr) {
			info.Valid = true
			info.Encrypted = true
			info.Message = "Passphrase-protected private key — a passphrase is required"
			return info
		}
	}
	info.Message = "Not a valid private key file"
	return info
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}

// hostKeyCallback implements strict / accept-new against known_hosts.
// A changed key is always rejected with a loud message (possible MITM
// or a rebuilt server — either way the user must decide, we never
// silently re-trust).
func hostKeyCallback(cfg Config) (ssh.HostKeyCallback, error) {
	path := cfg.KnownHostsPath
	if cfg.HostKeyPolicy == PolicyStrict {
		if _, err := os.Stat(path); err != nil {
			return nil, model.NewError("ssh_host_key_unknown",
				"SSH host-key policy is strict but no known_hosts file was found — connect once with accept-new (or ssh in a terminal) to record the host key",
				path, false)
		}
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		check, err := knownHostsChecker(path)
		if err != nil {
			if cfg.HostKeyPolicy == PolicyAcceptNew && errors.Is(err, os.ErrNotExist) {
				return appendKnownHost(path, hostname, key)
			}
			return model.NewError("ssh_host_key_unknown",
				"Could not read the known_hosts file", err.Error(), false)
		}
		err = check(hostname, remote, key)
		if err == nil {
			return nil
		}
		var keyErr *knownhosts.KeyError
		if errors.As(err, &keyErr) {
			if len(keyErr.Want) == 0 {
				// Unknown host.
				if cfg.HostKeyPolicy == PolicyAcceptNew {
					return appendKnownHost(path, hostname, key)
				}
				return model.NewError("ssh_host_key_unknown",
					"SSH host key is not in known_hosts and policy is strict — connect once with accept-new (or ssh in a terminal) to record it",
					hostname+" "+ssh.FingerprintSHA256(key), false)
			}
			return model.NewError("ssh_host_key_changed",
				"SSH host key has CHANGED for "+hostname+" — this can mean the server was rebuilt or the connection is being intercepted. Verify the new fingerprint with the server admin, then remove the old line from known_hosts",
				"presented "+ssh.FingerprintSHA256(key), false)
		}
		return model.NewError("ssh_host_key_unknown",
			"SSH host-key verification failed", err.Error(), false)
	}, nil
}

// knownHostsChecker loads known_hosts fresh on each handshake so keys
// recorded by a terminal ssh (or a previous accept-new) are honoured
// without restarting the app.
func knownHostsChecker(path string) (ssh.HostKeyCallback, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return knownhosts.New(path)
}

var knownHostsMu sync.Mutex

// appendKnownHost records a first-seen host key (accept-new),
// creating ~/.ssh (0700) and known_hosts (0600) when needed.
func appendKnownHost(path, hostname string, key ssh.PublicKey) error {
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return model.NewError("ssh_host_key_unknown",
				"Could not create the .ssh directory to record the host key", err.Error(), false)
		}
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return model.NewError("ssh_host_key_unknown",
			"Could not write known_hosts to record the host key", err.Error(), false)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		return model.NewError("ssh_host_key_unknown",
			"Could not write known_hosts to record the host key", err.Error(), false)
	}
	return nil
}
