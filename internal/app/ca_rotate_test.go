// 本文件测试双 CA 准备与元数据。
package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	capkg "github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/store"
)

func TestPrepareCARotation(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl not installed")
	}
	oldDir := filepath.Join(t.TempDir(), "oldca")
	newDir := filepath.Join(t.TempDir(), "newca")
	if _, err := capkg.Create(capkg.CreateRequest{Dir: oldDir, CommonName: "Old CA", Days: 30, KeyBits: 2048, Yes: true, AllowNonRoot: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := capkg.Create(capkg.CreateRequest{Dir: newDir, CommonName: "New CA", Days: 30, KeyBits: 2048, Yes: true, AllowNonRoot: true}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "neca.json"), fmt.Sprintf(`{"schemaVersion":1,"storePath":"%s"}`, jesc(filepath.Join(dir, "neca.db"))))
	ss := fmt.Sprintf(`{"schemaVersion":1,"platform":"ss","name":"ss","layout":"swanctl","paths":{"caCert":"%s","caKey":"%s","caConf":"%s","indexFile":"%s","serialFile":"%s","crlNumFile":"%s","clientsDir":"%s","trustBundleFile":"%s","trustCRLDir":"%s"},"instances":[{"id":"ikev2","service":"strongswan"}],"profiles":{"client":{"days":1,"keyBits":2048}}}`,
		jesc(filepath.Join(oldDir, "ca.crt")), jesc(filepath.Join(oldDir, "ca.key")),
		jesc(filepath.Join(oldDir, "openssl.cnf")), jesc(filepath.Join(oldDir, "index.txt")),
		jesc(filepath.Join(oldDir, "serial")), jesc(filepath.Join(oldDir, "crlnumber")),
		jesc(filepath.Join(dir, "clients")), jesc(filepath.Join(dir, "server", "ca-bundle.pem")),
		jesc(filepath.Join(dir, "server", "crls")))
	writeFile(t, filepath.Join(dir, "ss.json"), ss)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx := context.Background()
	pre, err := a.Issue(ctx, "ss", platform.IssueRequest{Name: "pre-generation", Profile: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if pre.Credential.CAFingerprint == "" {
		t.Fatal("pre-generation issue did not record CA fingerprint")
	}
	pre.Credential.Status = credential.StatusRevoked
	if err := a.store.SaveCredential(ctx, pre.Credential); err != nil {
		t.Fatal(err)
	}
	legacy := credential.Credential{
		ID: "ss/ikev2/legacy-empty", Platform: "ss", InstanceID: "ikev2",
		Name: "legacy-empty", Kind: credential.KindX509, Profile: "client",
		Status: credential.StatusActive,
	}
	if err := a.store.SaveCredential(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	res, err := a.PrepareCARotation(ctx, "ss", newDir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Generations) != 2 {
		t.Fatalf("generations = %+v", res.Generations)
	}
	if res.Generations[0].Status != CAGenerationActive || res.Generations[1].Status != CAGenerationPrepared {
		t.Fatalf("status = %+v", res.Generations)
	}
	if res.Generations[0].CRLFile != filepath.Join(oldDir, "crl.pem") {
		t.Fatalf("old crl = %q", res.Generations[0].CRLFile)
	}
	if res.Generations[1].CRLFile != filepath.Join(newDir, "crl.pem") {
		t.Fatalf("new crl = %q", res.Generations[1].CRLFile)
	}
	storedLegacy, err := a.store.GetCredential(ctx, legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if storedLegacy.CAFingerprint != res.Generations[0].Fingerprint {
		t.Fatalf("legacy fingerprint = %q, want %q", storedLegacy.CAFingerprint, res.Generations[0].Fingerprint)
	}
	legacy.CAFingerprint = storedLegacy.CAFingerprint
	legacy.Status = credential.StatusRevoked
	if err := a.store.SaveCredential(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	for _, gen := range []int{1, 2} {
		if _, err := a.GenerateCARotationCRL(ctx, "ss", gen); err != nil {
			t.Fatalf("generate crl %d: %v", gen, err)
		}
	}
	activated, err := a.ActivateCAGeneration(ctx, "ss", 2, true)
	if err != nil {
		t.Fatal(err)
	}
	if activated.Status != CAGenerationActive || activated.ActivatedAt.IsZero() {
		t.Fatalf("activated = %+v", activated)
	}
	all, err := a.CARotationStatus(ctx, "ss")
	if err != nil {
		t.Fatal(err)
	}
	if all[0].Status != CAGenerationRetiring || all[1].Status != CAGenerationActive {
		t.Fatalf("status after activate = %+v", all)
	}
	info, err := a.CAStatus(ctx, "ss")
	if err != nil {
		t.Fatal(err)
	}
	if info.Fingerprint != activated.Fingerprint {
		t.Fatalf("ca status fingerprint = %s, want %s", info.Fingerprint, activated.Fingerprint)
	}
	if info.CRLPath == "" {
		t.Fatal("activated generation did not sync CRL metadata")
	}
	issued, err := a.Issue(ctx, "ss", platform.IssueRequest{Name: "active-issued", Profile: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if issued.Credential.CAFingerprint != activated.Fingerprint {
		t.Fatalf("issue ca fingerprint = %s, want %s", issued.Credential.CAFingerprint, activated.Fingerprint)
	}
	trustDir := filepath.Join(t.TempDir(), "trust")
	bundle, err := a.ExportCATrustBundle(ctx, "ss", trustDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Entries) != 2 {
		t.Fatalf("trust entries = %+v", bundle.Entries)
	}
	for _, name := range []string{"ca-bundle.pem", "crl-1.pem", "crl-2.pem", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(trustDir, name)); err != nil {
			t.Fatalf("trust %s missing: %v", name, err)
		}
	}
	a.UseDriver(fakeDriver{})
	deployed, err := a.DeployCATrust(ctx, "ss", true, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !deployed.Reloaded || deployed.Backup == "" {
		t.Fatalf("deploy = %+v", deployed)
	}
	for _, file := range deployed.Files {
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("deployed %s missing: %v", file, err)
		}
	}
	before, err := os.ReadFile(filepath.Join(dir, "server", "ca-bundle.pem"))
	if err != nil {
		t.Fatal(err)
	}
	a.UseDriver(failingReloadDriver{fakeDriver{}})
	if _, err := a.DeployCATrust(ctx, "ss", true, false, false); err == nil {
		t.Fatal("expected reload failure")
	}
	after, err := os.ReadFile(filepath.Join(dir, "server", "ca-bundle.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("trust bundle was not rolled back")
	}
	retired, err := a.RetireCAGeneration(ctx, "ss", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if retired.Status != CAGenerationRetired || retired.RetiredAt.IsZero() {
		t.Fatalf("retired = %+v", retired)
	}
	if _, err := a.RetireCAGeneration(ctx, "ss", 2, true); err == nil {
		t.Fatal("active generation must not retire")
	}
}

type failingReloadDriver struct{ fakeDriver }

func (failingReloadDriver) Reload(context.Context) error { return fmt.Errorf("reload failed") }

func TestListIncludesRotationCredential(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.UseDriver(fakeDriver{})
	c := credential.Credential{ID: "ss/ikev2/rotated", Platform: "ss", InstanceID: "ikev2", Name: "rotated", Kind: credential.KindX509, Status: credential.StatusActive, CAFingerprint: "abc"}
	if err := a.store.SaveCredential(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	creds, err := a.List(context.Background(), "ss")
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range creds {
		if got.Name == "rotated" {
			return
		}
	}
	t.Fatalf("rotation credential missing: %+v", creds)
}

func TestCredentialCAFingerprint(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c := credential.Credential{ID: "ss/ikev2/x", Platform: "ss", InstanceID: "ikev2", Name: "x", Kind: credential.KindX509, Status: credential.StatusActive, CAFingerprint: "abc"}
	if err := a.store.SaveCredential(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	got, err := a.store.GetCredential(context.Background(), c.ID)
	if err != nil || got.CAFingerprint != "abc" {
		t.Fatalf("got = %+v err=%v", got, err)
	}
}

func TestRetireRejectsUnassignedCredentials(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx := context.Background()
	gen := store.CAGeneration{
		Platform: "ss", Generation: 1, Status: CAGenerationRetiring,
		Fingerprint: "old-ca", CreatedAt: time.Now().UTC(),
	}
	if err := a.store.SaveCAGeneration(ctx, gen); err != nil {
		t.Fatal(err)
	}
	legacy := credential.Credential{
		ID: "ss/ikev2/legacy", Platform: "ss", InstanceID: "ikev2",
		Name: "legacy", Kind: credential.KindX509, Profile: "client",
		Status: credential.StatusActive,
	}
	if err := a.store.SaveCredential(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RetireCAGeneration(ctx, "ss", 1, true); err == nil {
		t.Fatal("retire must reject active credentials without CA fingerprint")
	}
}
