// Package artifacts configures where pcaps are stored and optionally exported.
// Beta (0.2.0): emptyDir (default) or PVC mount + optional SCP offload.
package artifacts

import (
	"fmt"
	"os"
	"strings"
)

// StorageBackend selects the volume behind --artifacts-dir.
type StorageBackend string

const (
	StorageEmptyDir StorageBackend = "emptyDir"
	StoragePVC      StorageBackend = "pvc"
)

// ExportMethod selects optional remote copy after a successful upload.
type ExportMethod string

const (
	ExportNone ExportMethod = "none"
	ExportSCP  ExportMethod = "scp"
)

// Config is loaded from environment (operator Deployment / ConfigMap → env).
type Config struct {
	// Backend is emptyDir (default) or pvc. PVC mounting is a Deployment concern;
	// the process only needs ArtifactsDir to be writable.
	Backend StorageBackend

	// PVCName is informational / validated by install docs when Backend=pvc.
	PVCName string

	// Export is none (default) or scp.
	Export ExportMethod

	// SCP settings (used when Export=scp). Key material is read from files
	// typically projected from a Secret.
	SCPHost       string // host or user@host
	SCPPort       string // default 22
	SCPRemoteDir  string // remote directory (file lands as RemoteDir/filename)
	SCPUser       string // optional if not embedded in host
	SCPPrivateKey string // path to private key file (optional if SCPPassword set)
	SCPPassword   string // SSH password (optional if SCPPrivateKey set; lab/temp use)
	SCPKnownHosts string // optional known_hosts path; empty skips host key check (lab only)
}

// LoadConfigFromEnv reads PCAP_ARTIFACT_* variables.
func LoadConfigFromEnv() Config {
	cfg := Config{
		Backend:       StorageBackend(strings.ToLower(envOr("PCAP_ARTIFACT_STORAGE", string(StorageEmptyDir)))),
		PVCName:       os.Getenv("PCAP_ARTIFACT_PVC_NAME"),
		Export:        ExportMethod(strings.ToLower(envOr("PCAP_ARTIFACT_EXPORT", string(ExportNone)))),
		SCPHost:       os.Getenv("PCAP_ARTIFACT_SCP_HOST"),
		SCPPort:       envOr("PCAP_ARTIFACT_SCP_PORT", "22"),
		SCPRemoteDir:  envOr("PCAP_ARTIFACT_SCP_REMOTE_DIR", "/tmp/pcaps"),
		SCPUser:       os.Getenv("PCAP_ARTIFACT_SCP_USER"),
		SCPPrivateKey: envOr("PCAP_ARTIFACT_SCP_PRIVATE_KEY", "/var/run/secrets/pcap-scp/ssh-privatekey"),
		SCPPassword:   os.Getenv("PCAP_ARTIFACT_SCP_PASSWORD"),
		SCPKnownHosts: os.Getenv("PCAP_ARTIFACT_SCP_KNOWN_HOSTS"),
	}
	// Do not default private-key path when password auth is configured.
	if cfg.SCPPassword != "" && os.Getenv("PCAP_ARTIFACT_SCP_PRIVATE_KEY") == "" {
		cfg.SCPPrivateKey = ""
	}
	if cfg.Backend != StoragePVC {
		cfg.Backend = StorageEmptyDir
	}
	if cfg.Export != ExportSCP {
		cfg.Export = ExportNone
	}
	return cfg
}

// Validate returns a soft error string for misconfiguration (non-fatal at boot).
func (c Config) Validate() error {
	if c.Backend == StoragePVC && strings.TrimSpace(c.PVCName) == "" {
		return fmt.Errorf("PCAP_ARTIFACT_STORAGE=pvc requires PCAP_ARTIFACT_PVC_NAME")
	}
	if c.Export == ExportSCP {
		if strings.TrimSpace(c.SCPHost) == "" {
			return fmt.Errorf("PCAP_ARTIFACT_EXPORT=scp requires PCAP_ARTIFACT_SCP_HOST")
		}
		if strings.TrimSpace(c.SCPPrivateKey) == "" && strings.TrimSpace(c.SCPPassword) == "" {
			return fmt.Errorf("PCAP_ARTIFACT_EXPORT=scp requires a private key path or PCAP_ARTIFACT_SCP_PASSWORD")
		}
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
