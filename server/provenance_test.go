package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	loaderManifestFixture = "loader-manifest-fixture"
	mainManifestFixture   = "main-manifest-fixture"
)

func TestProvenanceCleanRepo(t *testing.T) {
	project := newGitFixture(t)
	head := gitFixtureOutput(t, project, "rev-parse", "HEAD")
	out := t.TempDir()
	writeAPKFixture(t, filepath.Join(out, "loader.apk"), loaderManifestFixture)
	writeAPKFixture(t, filepath.Join(out, "main.apk"), mainManifestFixture)

	prov, err := collectProvenance(project, out, "42", "cert-fixture")
	if err != nil {
		t.Fatalf("collectProvenance: %v", err)
	}
	if prov.Commit != head {
		t.Fatalf("commit = %q, want %q", prov.Commit, head)
	}
	if prov.Dirty {
		t.Fatal("dirty = true, want false")
	}
	if prov.LoaderSHA256 != sha256SumFile(t, filepath.Join(out, "loader.apk")) {
		t.Fatalf("loader hash = %q, want sha256sum of fixture", prov.LoaderSHA256)
	}
	if prov.MainSHA256 != sha256SumFile(t, filepath.Join(out, "main.apk")) {
		t.Fatalf("main hash = %q, want sha256sum of fixture", prov.MainSHA256)
	}
	if want := manifestSHA256(t, filepath.Join(out, "loader.apk")); prov.LoaderManifestSHA256 != want {
		t.Fatalf("loader manifest hash = %q, want %q", prov.LoaderManifestSHA256, want)
	}
	if want := manifestSHA256(t, filepath.Join(out, "main.apk")); prov.MainManifestSHA256 != want {
		t.Fatalf("main manifest hash = %q, want %q", prov.MainManifestSHA256, want)
	}
	if prov.ProtectPolicySHA256 != sha256SumFile(t, filepath.Join(project, "ProtectAntiLeak", "protect_policy.py")) {
		t.Fatalf("protect policy hash = %q, want sha256sum of fixture", prov.ProtectPolicySHA256)
	}
	if prov.VersionCode != "42" || prov.CertSHA256 != "cert-fixture" {
		t.Fatalf("version/cert = %q/%q", prov.VersionCode, prov.CertSHA256)
	}

	path := filepath.Join(out, "provenance.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("provenance.json: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("provenance.json mode = %o, want 600", info.Mode().Perm())
	}
	var written BuildProvenance
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &written); err != nil {
		t.Fatalf("provenance.json invalid: %v", err)
	}
	if written.SchemaVersion != provenanceSchemaVersion {
		t.Fatalf("schema = %d, want %d", written.SchemaVersion, provenanceSchemaVersion)
	}
}

func TestProvenanceDirtyTree(t *testing.T) {
	project := newGitFixture(t)
	out := t.TempDir()

	if err := os.WriteFile(filepath.Join(project, "tracked.txt"), []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	prov, err := collectProvenance(project, out, "1", "")
	if err != nil {
		t.Fatalf("collectProvenance: %v", err)
	}
	if !prov.Dirty {
		t.Fatal("dirty = false, want true")
	}
	if prov.Commit == provenanceUnknown || prov.StatusSHA256 == provenanceUnknown || prov.DiffSHA256 == provenanceUnknown {
		t.Fatalf("git fields = %q/%q/%q, want concrete values", prov.Commit, prov.StatusSHA256, prov.DiffSHA256)
	}
}

func TestProvenanceGeneratedFileDoesNotDirtyTheTree(t *testing.T) {
	project := newGitFixture(t)
	out := t.TempDir()
	generated := filepath.Join(project, "server", "keys", "camp_x", "campaign.json")
	if err := os.MkdirAll(filepath.Dir(generated), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generated, []byte("{\"build_count\":1}"), 0644); err != nil {
		t.Fatal(err)
	}
	gitFixtureRun(t, project, "add", ".")
	gitFixtureRun(t, project, "commit", "-m", "generated fixture")
	if err := os.WriteFile(generated, []byte("{\"build_count\":2}"), 0644); err != nil {
		t.Fatal(err)
	}

	prov, err := collectProvenance(project, out, "1", "")
	if err != nil {
		t.Fatalf("collectProvenance: %v", err)
	}
	if prov.Dirty {
		t.Fatal("builder-generated campaign.json marked the tree dirty")
	}
	if prov.GeneratedSHA256 == provenanceUnknown || prov.GeneratedSHA256 == hashBytes(nil) {
		t.Fatalf("generated hash = %q, want the filtered status hash", prov.GeneratedSHA256)
	}

	if err := os.WriteFile(filepath.Join(project, "tracked.txt"), []byte("real change"), 0644); err != nil {
		t.Fatal(err)
	}
	prov, err = collectProvenance(project, out, "2", "")
	if err != nil {
		t.Fatalf("collectProvenance dirty: %v", err)
	}
	if !prov.Dirty {
		t.Fatal("real change not marked dirty")
	}
}

func TestProvenanceNonRepo(t *testing.T) {
	project := t.TempDir()
	out := t.TempDir()

	prov, err := collectProvenance(project, out, "7", "")
	if err != nil {
		t.Fatalf("collectProvenance: %v", err)
	}
	if prov.Commit != provenanceUnknown {
		t.Fatalf("commit = %q, want %q", prov.Commit, provenanceUnknown)
	}
	if prov.StatusSHA256 != provenanceUnknown || prov.DiffSHA256 != provenanceUnknown {
		t.Fatalf("git hashes = %q/%q, want unknown", prov.StatusSHA256, prov.DiffSHA256)
	}
	if prov.GeneratedSHA256 != provenanceUnknown {
		t.Fatalf("generated hash = %q, want unknown", prov.GeneratedSHA256)
	}
	if prov.LoaderSHA256 != provenanceUnknown || prov.MainSHA256 != provenanceUnknown {
		t.Fatalf("apk hashes = %q/%q, want unknown", prov.LoaderSHA256, prov.MainSHA256)
	}
	if _, err := os.Stat(filepath.Join(out, "provenance.json")); err != nil {
		t.Fatalf("provenance.json should still be written: %v", err)
	}
}

// newGitFixture creates a committed repository with the policy file present.
func newGitFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitFixtureRun(t, dir, "init")
	gitFixtureRun(t, dir, "config", "user.email", "test@example.com")
	gitFixtureRun(t, dir, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(dir, "ProtectAntiLeak"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ProtectAntiLeak", "protect_policy.py"), []byte("POLICY = 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("clean"), 0644); err != nil {
		t.Fatal(err)
	}
	gitFixtureRun(t, dir, "add", ".")
	gitFixtureRun(t, dir, "commit", "-m", "fixture")
	return dir
}

func gitFixtureRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func gitFixtureOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

func writeAPKFixture(t *testing.T, path, manifest string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func sha256SumFile(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("sha256sum", path).Output()
	if err != nil {
		t.Fatalf("sha256sum %s: %v", path, err)
	}
	return strings.Fields(string(out))[0]
}

func manifestSHA256(t *testing.T, apk string) string {
	t.Helper()
	out, err := exec.Command("sh", "-c", `unzip -p "$1" AndroidManifest.xml | sha256sum`, "sh", apk).Output()
	if err != nil {
		t.Fatalf("hash manifest of %s: %v", apk, err)
	}
	return strings.Fields(string(out))[0]
}

func TestHashManifestReadsLongEntryZip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.apk")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(strings.Repeat("a", 300) + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	w, err = zw.Create("AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(mainManifestFixture)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	want := manifestSHA256(t, path)
	if got := hashManifestOrUnknown(path); got != want {
		t.Fatalf("manifest hash = %q, want %q", got, want)
	}
	if got := hashManifestOrUnknown(filepath.Join(t.TempDir(), "missing.apk")); got != provenanceUnknown {
		t.Fatalf("missing apk hash = %q", got)
	}
}

func TestSplitGeneratedStatusHidesCampaignArtifacts(t *testing.T) {
	status := []byte(" M app/src/app/google-services.json\n?? server/keys/camp_abc/\n M server/hub.go\n")
	filtered, generated := splitGeneratedStatus(status)
	if string(filtered) != " M server/hub.go\n" {
		t.Fatalf("filtered = %q", filtered)
	}
	if !strings.Contains(string(generated), "google-services.json") || !strings.Contains(string(generated), "server/keys/") {
		t.Fatalf("generated = %q", generated)
	}
}
