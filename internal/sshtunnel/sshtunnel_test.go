package sshtunnel

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"

	"golang.org/x/crypto/ssh"
)

// testSSHD is a minimal in-process SSH server: key + password auth and
// direct-tcpip forwarding to a real local TCP target (like a database
// listening on the server side).
type testSSHD struct {
	addr     string
	hostKey  ssh.PublicKey
	listener net.Listener
}

func makeKey(t *testing.T) (ed25519.PrivateKey, ssh.Signer) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return priv, signer
}

func writeKeyFile(t *testing.T, priv ed25519.PrivateKey) string {
	t.Helper()
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func startSSHD(t *testing.T, clientPub ssh.PublicKey) *testSSHD {
	t.Helper()
	_, hostSigner := makeKey(t)
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if clientPub != nil && string(key.Marshal()) == string(clientPub.Marshal()) {
				return nil, nil
			}
			return nil, errAuth
		},
		PasswordCallback: func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if string(password) == "ssh-pass" {
				return nil, nil
			}
			return nil, errAuth
		},
	}
	cfg.AddHostKey(hostSigner)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &testSSHD{addr: listener.Addr().String(), hostKey: hostSigner.PublicKey(), listener: listener}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.handle(conn, cfg)
		}
	}()
	return s
}

var errAuth = &authError{}

type authError struct{}

func (*authError) Error() string { return "permission denied" }

func (s *testSSHD) handle(conn net.Conn, cfg *ssh.ServerConfig) {
	serverConn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer serverConn.Close()
	go ssh.DiscardRequests(reqs)
	for chReq := range chans {
		if chReq.ChannelType() != "direct-tcpip" {
			chReq.Reject(ssh.UnknownChannelType, "only direct-tcpip")
			continue
		}
		var payload struct {
			Host       string
			Port       uint32
			OriginHost string
			OriginPort uint32
		}
		if err := ssh.Unmarshal(chReq.ExtraData(), &payload); err != nil {
			chReq.Reject(ssh.ConnectionFailed, "bad payload")
			continue
		}
		target, err := net.Dial("tcp", net.JoinHostPort(payload.Host, strconv.Itoa(int(payload.Port))))
		if err != nil {
			chReq.Reject(ssh.ConnectionFailed, err.Error())
			continue
		}
		channel, requests, err := chReq.Accept()
		if err != nil {
			target.Close()
			continue
		}
		go ssh.DiscardRequests(requests)
		go func() {
			defer channel.Close()
			defer target.Close()
			go io.Copy(target, channel)
			io.Copy(channel, target)
		}()
	}
}

// startEcho starts a TCP echo server standing in for the database.
func startEcho(t *testing.T) (host string, port int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); io.Copy(conn, conn) }()
		}
	}()
	return "127.0.0.1", listener.Addr().(*net.TCPAddr).Port
}

func (s *testSSHD) config(t *testing.T, remoteHost string, remotePort int) Config {
	t.Helper()
	host, portStr, err := net.SplitHostPort(s.addr)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portStr)
	return Config{
		Host: host, Port: port, User: "smith",
		KnownHostsPath: filepath.Join(t.TempDir(), "known_hosts"),
		Timeout:        5 * time.Second,
		RemoteHost:     remoteHost, RemotePort: remotePort,
	}
}

func echoThrough(t *testing.T, tunnel *Tunnel, msg string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", tunnel.LocalAddr(), 5*time.Second)
	if err != nil {
		t.Fatalf("dial tunnel: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatalf("write through tunnel: %v", err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read through tunnel: %v", err)
	}
	if string(buf) != msg {
		t.Fatalf("echo = %q, want %q", buf, msg)
	}
}

func TestTunnelKeyAuthAcceptNewThenStrict(t *testing.T) {
	clientPriv, clientSigner := makeKey(t)
	sshd := startSSHD(t, clientSigner.PublicKey())
	remoteHost, remotePort := startEcho(t)

	cfg := sshd.config(t, remoteHost, remotePort)
	cfg.KeyPath = writeKeyFile(t, clientPriv)
	cfg.HostKeyPolicy = PolicyAcceptNew

	tunnel, err := Dial(cfg)
	if err != nil {
		t.Fatalf("dial accept-new: %v", err)
	}
	echoThrough(t, tunnel, "hello-db")
	if err := tunnel.Close(); err != nil {
		t.Fatal(err)
	}
	// Close is idempotent and the listener is gone.
	_ = tunnel.Close()
	if conn, err := net.DialTimeout("tcp", tunnel.LocalAddr(), time.Second); err == nil {
		conn.Close()
		t.Fatal("tunnel listener still accepting after Close")
	}
	// accept-new recorded the host key.
	raw, err := os.ReadFile(cfg.KnownHostsPath)
	if err != nil || !strings.Contains(string(raw), "ssh-ed25519") {
		t.Fatalf("known_hosts not written: %v %q", err, raw)
	}
	// Strict now succeeds against the recorded key.
	cfg.HostKeyPolicy = PolicyStrict
	tunnel2, err := Dial(cfg)
	if err != nil {
		t.Fatalf("dial strict after accept-new: %v", err)
	}
	echoThrough(t, tunnel2, "strict-ok")
	tunnel2.Close()
}

func TestTunnelStrictUnknownAndChangedKeyRejected(t *testing.T) {
	clientPriv, clientSigner := makeKey(t)
	sshd := startSSHD(t, clientSigner.PublicKey())
	remoteHost, remotePort := startEcho(t)

	cfg := sshd.config(t, remoteHost, remotePort)
	cfg.KeyPath = writeKeyFile(t, clientPriv)
	cfg.HostKeyPolicy = PolicyStrict

	// No known_hosts at all: strict refuses before dialling.
	if _, err := Dial(cfg); err == nil ||
		!strings.Contains(err.Error(), "strict") {
		t.Fatalf("strict without known_hosts: err = %v", err)
	}
	// Empty known_hosts: unknown host rejected in strict mode.
	if err := os.WriteFile(cfg.KnownHostsPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Dial(cfg)
	assertAppErrorCode(t, err, "ssh_host_key_unknown")

	// Record a DIFFERENT host key for this address: changed-key
	// rejection in both policies.
	_, otherSigner := makeKey(t)
	// Non-standard port: known_hosts uses [host]:port form.
	line := "[" + cfg.Host + "]:" + strconv.Itoa(cfg.Port) + " " +
		strings.TrimSpace(string(ssh.MarshalAuthorizedKey(otherSigner.PublicKey()))) + "\n"
	if err := os.WriteFile(cfg.KnownHostsPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_host_key_changed")
	cfg.HostKeyPolicy = PolicyAcceptNew
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_host_key_changed")
}

func TestTunnelPasswordAuthAndWrongPassword(t *testing.T) {
	sshd := startSSHD(t, nil)
	remoteHost, remotePort := startEcho(t)
	cfg := sshd.config(t, remoteHost, remotePort)
	cfg.Password = "ssh-pass"

	tunnel, err := Dial(cfg)
	if err != nil {
		t.Fatalf("password dial: %v", err)
	}
	echoThrough(t, tunnel, "pw-ok")
	tunnel.Close()

	cfg.Password = "wrong"
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_auth_failed")
}

func TestTunnelValidationAndKeyErrors(t *testing.T) {
	base := Config{Host: "example.com", User: "smith", Password: "x",
		RemoteHost: "127.0.0.1", RemotePort: 5432}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	cases := []struct {
		mutate func(*Config)
		code   string
	}{
		{func(c *Config) { c.Host = "" }, "invalid_ssh"},
		{func(c *Config) { c.User = "" }, "invalid_ssh"},
		{func(c *Config) { c.Port = 70000 }, "invalid_ssh"},
		{func(c *Config) { c.RemotePort = 0 }, "invalid_ssh"},
		{func(c *Config) { c.HostKeyPolicy = "yolo" }, "invalid_ssh"},
		{func(c *Config) { c.Password = "" }, "invalid_ssh"},
	}
	for i, tc := range cases {
		cfg := base
		tc.mutate(&cfg)
		assertAppErrorCode(t, cfg.Validate(), tc.code)
		_ = i
	}

	// Passphrase-protected key without a passphrase: clear named
	// error, not a parse dump.
	priv, _ := makeKey(t)
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "id_enc")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := base
	cfg.Password = ""
	cfg.KeyPath = keyPath
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_key_passphrase")

	cfg.KeyPath = filepath.Join(t.TempDir(), "missing")
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_key_unreadable")
}

func TestConfigFromProfileDefaults(t *testing.T) {
	cfg := ConfigFromProfile(model.Profile{
		Driver: "mysql", SSHHost: "bastion", SSHUser: "smith",
		ConnectTimeoutSec: 9,
	}, "pw", "key-pass")
	if cfg.Port != 0 && cfg.Port != 22 {
		t.Fatalf("ssh port = %d", cfg.Port)
	}
	cfg.Normalize()
	if cfg.Port != 22 || cfg.RemoteHost != "127.0.0.1" || cfg.RemotePort != 3306 ||
		cfg.HostKeyPolicy != PolicyAcceptNew || cfg.Timeout != 9*time.Second {
		t.Fatalf("cfg = %+v", cfg)
	}
	pg := ConfigFromProfile(model.Profile{Driver: "postgres", Host: "db.internal"}, "", "")
	if pg.RemoteHost != "db.internal" || pg.RemotePort != 5432 {
		t.Fatalf("pg cfg = %+v", pg)
	}
}

func assertAppErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s, got nil", code)
	}
	appErr, ok := err.(*model.AppError)
	if !ok {
		t.Fatalf("error %T %v is not *model.AppError (want code %s)", err, err, code)
	}
	if appErr.Code != code {
		t.Fatalf("error code = %s (%v), want %s", appErr.Code, err, code)
	}
}

func writeEncryptedKeyFile(t *testing.T, priv ed25519.PrivateKey, passphrase string) string {
	t.Helper()
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(passphrase))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "id_ed25519_enc")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTunnelEncryptedKeyAuth(t *testing.T) {
	clientPriv, clientSigner := makeKey(t)
	sshd := startSSHD(t, clientSigner.PublicKey())
	remoteHost, remotePort := startEcho(t)

	cfg := sshd.config(t, remoteHost, remotePort)
	cfg.KeyPath = writeEncryptedKeyFile(t, clientPriv, "correct horse")
	cfg.KeyPassphrase = "correct horse"

	tunnel, err := Dial(cfg)
	if err != nil {
		t.Fatalf("encrypted-key dial: %v", err)
	}
	echoThrough(t, tunnel, "enc-ok")
	tunnel.Close()

	// Wrong passphrase: named error, passphrase never echoed.
	cfg.KeyPassphrase = "wrong horse"
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_key_passphrase_wrong")
	if strings.Contains(err.Error(), "wrong horse") {
		t.Fatalf("error leaked passphrase: %v", err)
	}

	// Missing passphrase: named error asking for one.
	cfg.KeyPassphrase = ""
	_, err = Dial(cfg)
	assertAppErrorCode(t, err, "ssh_key_passphrase")
}

func TestInspectKey(t *testing.T) {
	priv, _ := makeKey(t)
	plain := writeKeyFile(t, priv)
	if info := InspectKey(plain); !info.Exists || !info.Valid || info.Encrypted {
		t.Fatalf("plain key info = %+v", info)
	}
	enc := writeEncryptedKeyFile(t, priv, "pw")
	if info := InspectKey(enc); !info.Exists || !info.Valid || !info.Encrypted {
		t.Fatalf("encrypted key info = %+v", info)
	}
	if info := InspectKey(filepath.Join(t.TempDir(), "missing")); info.Exists || info.Valid {
		t.Fatalf("missing key info = %+v", info)
	}
	garbage := filepath.Join(t.TempDir(), "garbage")
	if err := os.WriteFile(garbage, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if info := InspectKey(garbage); !info.Exists || info.Valid || info.Encrypted {
		t.Fatalf("garbage key info = %+v", info)
	}
	if info := InspectKey(""); info.Exists || info.Valid {
		t.Fatalf("empty path info = %+v", info)
	}
}
