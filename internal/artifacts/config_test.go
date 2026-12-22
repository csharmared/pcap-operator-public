package artifacts

import (
	"os"
	"testing"
)

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("PCAP_ARTIFACT_STORAGE", "")
	t.Setenv("PCAP_ARTIFACT_EXPORT", "")
	_ = os.Unsetenv("PCAP_ARTIFACT_STORAGE")
	_ = os.Unsetenv("PCAP_ARTIFACT_EXPORT")
	cfg := LoadConfigFromEnv()
	if cfg.Backend != StorageEmptyDir {
		t.Fatalf("backend=%s", cfg.Backend)
	}
	if cfg.Export != ExportNone {
		t.Fatalf("export=%s", cfg.Export)
	}
}

func TestLoadConfigPVCAndSCP(t *testing.T) {
	t.Setenv("PCAP_ARTIFACT_STORAGE", "pvc")
	t.Setenv("PCAP_ARTIFACT_PVC_NAME", "pcap-artifacts")
	t.Setenv("PCAP_ARTIFACT_EXPORT", "scp")
	t.Setenv("PCAP_ARTIFACT_SCP_HOST", "bastion.example.com")
	t.Setenv("PCAP_ARTIFACT_SCP_USER", "cloud-user")
	cfg := LoadConfigFromEnv()
	if cfg.Backend != StoragePVC || cfg.PVCName != "pcap-artifacts" {
		t.Fatalf("pvc cfg=%+v", cfg)
	}
	if cfg.Export != ExportSCP {
		t.Fatalf("export=%s", cfg.Export)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateSCPRequiresHost(t *testing.T) {
	cfg := Config{Export: ExportSCP, SCPPrivateKey: "/tmp/key"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateSCPPasswordOnly(t *testing.T) {
	cfg := Config{Export: ExportSCP, SCPHost: "bastion.example.com", SCPPassword: "temp"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateSCPAcceptsPassword(t *testing.T) {
	cfg := Config{Export: ExportSCP, SCPHost: "bastion.example.com", SCPPassword: "temp"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}
