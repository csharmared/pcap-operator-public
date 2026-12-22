package artifacts

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Exporter copies a local artifact to a remote destination after upload.
type Exporter interface {
	Export(ctx context.Context, localFile, remoteName string) (remotePath string, err error)
	Method() ExportMethod
}

// NewExporter builds an exporter from config. Returns a no-op for ExportNone.
func NewExporter(cfg Config) (Exporter, error) {
	switch cfg.Export {
	case ExportSCP:
		return newSCPExporter(cfg)
	default:
		return noopExporter{}, nil
	}
}

type noopExporter struct{}

func (noopExporter) Method() ExportMethod { return ExportNone }
func (noopExporter) Export(context.Context, string, string) (string, error) {
	return "", nil
}

type scpExporter struct {
	cfg Config
}

func newSCPExporter(cfg Config) (*scpExporter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &scpExporter{cfg: cfg}, nil
}

func (e *scpExporter) Method() ExportMethod { return ExportSCP }

func (e *scpExporter) Export(ctx context.Context, localFile, remoteName string) (string, error) {
	auth, err := buildSSHAuth(e.cfg)
	if err != nil {
		return "", err
	}

	user, host := splitUserHost(e.cfg.SCPUser, e.cfg.SCPHost)
	if user == "" {
		return "", fmt.Errorf("scp user missing (set PCAP_ARTIFACT_SCP_USER or user@host)")
	}

	hostKeyCallback := ssh.InsecureIgnoreHostKey() //nolint:gosec // lab default when known_hosts unset
	if strings.TrimSpace(e.cfg.SCPKnownHosts) != "" {
		cb, err := knownhosts.New(e.cfg.SCPKnownHosts)
		if err != nil {
			return "", fmt.Errorf("load known_hosts: %w", err)
		}
		hostKeyCallback = cb
	}

	addr := net.JoinHostPort(host, e.cfg.SCPPort)
	clientCfg := &ssh.ClientConfig{
		User:            user,
		Auth:            auth,
		HostKeyCallback: hostKeyCallback,
		Timeout:         30 * time.Second,
	}

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", fmt.Errorf("dial %s: %w", addr, err)
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, clientCfg)
	if err != nil {
		_ = conn.Close()
		return "", fmt.Errorf("ssh handshake %s: %w", addr, err)
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()

	remoteDir := strings.TrimRight(e.cfg.SCPRemoteDir, "/")
	base := filepath.Base(remoteName)
	remotePath := path.Join(remoteDir, base)

	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	f, err := os.Open(localFile)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}

	w, err := session.StdinPipe()
	if err != nil {
		return "", err
	}
	errCh := make(chan error, 1)
	go func() {
		defer w.Close()
		if _, err := fmt.Fprintf(w, "C0644 %d %s\n", st.Size(), base); err != nil {
			errCh <- err
			return
		}
		if _, err := io.Copy(w, f); err != nil {
			errCh <- err
			return
		}
		if _, err := w.Write([]byte{0}); err != nil {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	if err := session.Start("scp -t " + shellQuote(remoteDir)); err != nil {
		return "", fmt.Errorf("scp -t: %w", err)
	}
	if err := <-errCh; err != nil {
		return "", err
	}
	if err := session.Wait(); err != nil {
		return "", fmt.Errorf("scp wait: %w", err)
	}
	return fmt.Sprintf("%s@%s:%s", user, host, remotePath), nil
}

func buildSSHAuth(cfg Config) ([]ssh.AuthMethod, error) {
	var auth []ssh.AuthMethod
	if pw := strings.TrimSpace(cfg.SCPPassword); pw != "" {
		auth = append(auth, ssh.Password(pw))
	}
	if keyPath := strings.TrimSpace(cfg.SCPPrivateKey); keyPath != "" {
		keyPEM, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, fmt.Errorf("read scp private key: %w", err)
		}
		signer, err := ssh.ParsePrivateKey(keyPEM)
		if err != nil {
			return nil, fmt.Errorf("parse scp private key: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if len(auth) == 0 {
		return nil, fmt.Errorf("scp requires a private key or password")
	}
	return auth, nil
}

func splitUserHost(user, hostField string) (string, string) {
	hostField = strings.TrimSpace(hostField)
	if strings.Contains(hostField, "@") {
		parts := strings.SplitN(hostField, "@", 2)
		return parts[0], parts[1]
	}
	return strings.TrimSpace(user), hostField
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}
