package license

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManagerSourceOverridesExpiredLocalFile(t *testing.T) {
	pub, priv := testKeyPair(t)
	now := time.Now()
	expired := sampleClaims(ptr(now.Add(-30*24*time.Hour)), false)
	expiredData, err := Sign(expired, priv)
	if err != nil {
		t.Fatal(err)
	}
	valid := sampleClaims(ptr(now.Add(365*24*time.Hour)), false)
	valid.LicenseID = "LIC-SOURCE-VALID"
	validData, err := Sign(valid, priv)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "vocara.lic")
	if err := os.WriteFile(path, expiredData, 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManagerWithKey(Config{File: path}, pub)
	m.SetSource(func() ([]byte, error) { return validData, nil })
	if err := m.Load(); err != nil {
		t.Fatalf("Load from source failed: %v", err)
	}
	if m.Status() != StateValid {
		t.Fatalf("status = %s, want valid; message=%s", m.Status(), m.Result().Message)
	}
	if m.Claims() == nil || m.Claims().LicenseID != valid.LicenseID {
		t.Fatalf("claims = %+v, want source license %s", m.Claims(), valid.LicenseID)
	}
}

func TestBindingInstallProviderOutageUsesCachedID(t *testing.T) {
	pub, priv := testKeyPair(t)
	dir := t.TempDir()
	path := writeSignedLicense(t, dir, makeClaims(Fingerprint{
		Mode:   FingerprintModeInstall,
		Values: []string{"inst-1"},
	}), priv)

	available := true
	m := NewManagerWithKey(Config{File: path}, pub)
	m.SetInstallIDProvider(InstallIDProviderFunc(func() (string, error) {
		if !available {
			return "", errors.New("redis temporarily unavailable")
		}
		return "inst-1", nil
	}))
	if err := m.Load(); err != nil {
		t.Fatalf("first load failed: %v", err)
	}

	available = false
	if err := m.Load(); err != nil {
		t.Fatalf("install ID outage should use cached value: %v", err)
	}
	if m.Status() != StateValid {
		t.Fatalf("status = %s, want valid; message=%s", m.Status(), m.Result().Message)
	}
}

func TestManagerSourceOutageReusesLastSourceLicense(t *testing.T) {
	pub, priv := testKeyPair(t)
	now := time.Now()
	valid := sampleClaims(ptr(now.Add(365*24*time.Hour)), false)
	validData, err := Sign(valid, priv)
	if err != nil {
		t.Fatal(err)
	}
	expired := sampleClaims(ptr(now.Add(-30*24*time.Hour)), false)
	expiredData, err := Sign(expired, priv)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "vocara.lic")
	if err := os.WriteFile(path, expiredData, 0o600); err != nil {
		t.Fatal(err)
	}
	sourceAvailable := true
	m := NewManagerWithKey(Config{File: path}, pub)
	m.SetSource(func() ([]byte, error) {
		if !sourceAvailable {
			return nil, errors.New("database temporarily unavailable")
		}
		return validData, nil
	})
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}

	sourceAvailable = false
	if err := m.Load(); err != nil {
		t.Fatalf("source outage should re-evaluate cached source license: %v", err)
	}
	if m.Status() != StateValid {
		t.Fatalf("status = %s, want valid; stale local file must not replace cached source license", m.Status())
	}
	if m.Claims() == nil || m.Claims().LicenseID != valid.LicenseID {
		t.Fatalf("unexpected claims after source outage: %+v", m.Claims())
	}
}
