package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// provenanceSchemaVersion versions the provenance.json contract. Bump it when
// a field changes meaning or is removed.
const provenanceSchemaVersion = 1

// provenanceUnknown marks a field whose source could not be read. It must never
// be treated as proof that the value was absent or that the tree was clean.
const provenanceUnknown = "unknown"

const provenanceGitTimeout = 10 * time.Second

// BuildProvenance records what produced a build so an APK can be tied back to
// a tree state. Hashes describe inputs and outputs; they are evidence for the
// operator, not a signature.
type BuildProvenance struct {
	SchemaVersion        int    `json:"schema_version"`
	Commit               string `json:"commit"`
	Dirty                bool   `json:"dirty"`
	StatusSHA256         string `json:"status_sha256"`
	DiffSHA256           string `json:"diff_sha256"`
	ProtectPolicySHA256  string `json:"protect_policy_sha256"`
	GoVersion            string `json:"go_version"`
	BuiltAt              string `json:"built_at"`
	VersionCode          string `json:"version_code"`
	LoaderSHA256         string `json:"loader_sha256"`
	MainSHA256           string `json:"main_sha256"`
	LoaderManifestSHA256 string `json:"loader_manifest_sha256"`
	MainManifestSHA256   string `json:"main_manifest_sha256"`
	CertSHA256           string `json:"cert_sha256"`
}

// collectProvenance gathers build inputs and output hashes, then writes
// provenance.json into outDir. Individual read failures degrade to "unknown";
// the error is reserved for the final JSON write.
func collectProvenance(projectDir, outDir, versionCode, certSHA string) (BuildProvenance, error) {
	prov := BuildProvenance{
		SchemaVersion:        provenanceSchemaVersion,
		Commit:               provenanceUnknown,
		StatusSHA256:         provenanceUnknown,
		DiffSHA256:           provenanceUnknown,
		ProtectPolicySHA256:  hashFileOrUnknown(filepath.Join(projectDir, "ProtectAntiLeak", "protect_policy.py")),
		GoVersion:            runtime.Version(),
		BuiltAt:              time.Now().UTC().Format(time.RFC3339),
		VersionCode:          versionCode,
		LoaderSHA256:         hashFileOrUnknown(filepath.Join(outDir, "loader.apk")),
		MainSHA256:           hashFileOrUnknown(filepath.Join(outDir, "main.apk")),
		LoaderManifestSHA256: hashManifestOrUnknown(filepath.Join(outDir, "loader.apk")),
		MainManifestSHA256:   hashManifestOrUnknown(filepath.Join(outDir, "main.apk")),
		CertSHA256:           certSHA,
	}

	prov.Commit, prov.Dirty, prov.StatusSHA256, prov.DiffSHA256 = collectGitState(projectDir)

	data, err := json.MarshalIndent(prov, "", "  ")
	if err != nil {
		return prov, err
	}
	data = append(data, '\n')
	path := filepath.Join(outDir, "provenance.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return prov, fmt.Errorf("provenance.json: %w", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		return prov, fmt.Errorf("provenance.json chmod: %w", err)
	}
	return prov, nil
}

// collectGitState returns commit, dirty, status hash and diff hash. Any git
// failure (including a non-repo directory) leaves the corresponding values at
// "unknown" so the build still succeeds.
func collectGitState(projectDir string) (commit string, dirty bool, statusSHA, diffSHA string) {
	commit, statusSHA, diffSHA = provenanceUnknown, provenanceUnknown, provenanceUnknown

	ctx, cancel := context.WithTimeout(context.Background(), provenanceGitTimeout)
	defer cancel()

	out, err := gitBytes(ctx, projectDir, "rev-parse", "HEAD")
	if err != nil {
		return commit, false, statusSHA, diffSHA
	}
	commit = strings.TrimSpace(string(out))

	status, err := gitBytes(ctx, projectDir, "status", "--porcelain")
	if err == nil {
		dirty = len(bytes.TrimSpace(status)) > 0
		statusSHA = hashBytes(status)
	}

	ctxDiff, cancelDiff := context.WithTimeout(context.Background(), provenanceGitTimeout)
	defer cancelDiff()
	h := sha256.New()
	if err := gitStream(ctxDiff, projectDir, h, "diff", "--binary", "HEAD"); err == nil {
		diffSHA = hex.EncodeToString(h.Sum(nil))
	}
	return commit, dirty, statusSHA, diffSHA
}

// gitBytes runs git with optional locks off and returns stdout.
func gitBytes(ctx context.Context, projectDir string, args ...string) ([]byte, error) {
	cmd := gitCommand(ctx, projectDir, args...)
	return cmd.Output()
}

// gitStream runs git with stdout streamed into h, so large binary diffs never
// stay in memory as a single slice.
func gitStream(ctx context.Context, projectDir string, h hash.Hash, args ...string) error {
	cmd := gitCommand(ctx, projectDir, args...)
	cmd.Stdout = h
	cmd.Stderr = io.Discard
	return cmd.Run()
}

func gitCommand(ctx context.Context, projectDir string, args ...string) *exec.Cmd {
	cmdArgs := append([]string{"-C", projectDir}, args...)
	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd
}

func hashFileOrUnknown(path string) string {
	sum, err := sha256File(path)
	if err != nil {
		return provenanceUnknown
	}
	return sum
}

// hashManifestOrUnknown hashes AndroidManifest.xml inside apk without extracting
// it. unzip derives the entry from the central directory, which is what the
// platform reads, unlike the spoofed local header.
func hashManifestOrUnknown(apk string) string {
	ctx, cancel := context.WithTimeout(context.Background(), provenanceGitTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "unzip", "-p", apk, "AndroidManifest.xml")
	h := sha256.New()
	cmd.Stdout = h
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return provenanceUnknown
	}
	return hex.EncodeToString(h.Sum(nil))
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
