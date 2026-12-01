package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	mrand "math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Campaign is one distribution wave. The package name and the signing key are
// created together and never change again, so rebuilds inside the campaign can
// update the app installed on devices. Different campaigns use different
// package + key and therefore never update over each other.
type Campaign struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Package         string `json:"package"`
	KeyAlias        string `json:"key_alias"`
	KeyPass         string `json:"key_pass"`
	CertSHA256      string `json:"cert_sha256"`
	CreatedAt       int64  `json:"created_at"`
	CreatedBy       string `json:"created_by"`
	NextVersionCode int64  `json:"next_version_code"`
	LoaderPackage   string `json:"loader_package,omitempty"`
	LastBuiltAt     int64  `json:"last_built_at,omitempty"`
	BuildCount      int    `json:"build_count"`
}

// CampaignStore persists campaigns under keys/<id>/campaign.json. Keystores
// live beside the JSON, outside data/, so a database reset does not destroy
// the keys that already signed distributed APKs.
type CampaignStore struct {
	mu   sync.Mutex
	dir  string
	list map[string]*Campaign
}

var campaignPackageRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){2,4}$`)

var certDigestRe = regexp.MustCompile(`(?i)certificate SHA-256 digest:\s*([0-9a-f:]{64,95})`)

const campaignWords = "agenda alerta ancora atlas aurora brisa campo carta centro cesta chama cidade clima costa delta destino eco estilo farol fase fonte forca guia hora ideia ilha inicio janela linha litoral mapa marco mata medida memo mundo norte nota onda pagina passo pico plano portal posto praia ponto rota rumo sinal sitio solar sul tempo trilha uniao valor via verde vida vista"

func NewCampaignStore(dir string) *CampaignStore {
	// Absolute paths: the keystore is handed to Gradle, whose rootProject.file()
	// would otherwise resolve "keys/..." against the project root, not server/.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	s := &CampaignStore{dir: dir, list: make(map[string]*Campaign)}
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Printf("campaigns: could not create %s: %v", dir, err)
		return s
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Printf("campaigns: could not list %s: %v", dir, err)
		return s
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name(), "campaign.json"))
		if err != nil {
			continue
		}
		var c Campaign
		if err := json.Unmarshal(data, &c); err != nil || c.ID == "" {
			continue
		}
		s.list[c.ID] = &c
	}
	if len(s.list) == 0 {
		c, err := s.createLocked("Padrão", "com.bytrat.app", "system")
		if err != nil {
			log.Printf("campaigns: could not create the default campaign: %v", err)
		} else {
			log.Printf("campaigns: default campaign created (package %s)", c.Package)
		}
	}
	return s
}

func (s *CampaignStore) List() []Campaign {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Campaign, 0, len(s.list))
	for _, c := range s.list {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// Public returns the campaign record without the signing password. The panel
// never needs it: signing happens server-side.
func (c *Campaign) Public() map[string]any {
	return map[string]any{
		"id":                c.ID,
		"name":              c.Name,
		"package":           c.Package,
		"key_alias":         c.KeyAlias,
		"cert_sha256":       c.CertSHA256,
		"created_at":        c.CreatedAt,
		"created_by":        c.CreatedBy,
		"next_version_code": c.NextVersionCode,
		"last_built_at":     c.LastBuiltAt,
		"build_count":       c.BuildCount,
	}
}

func (s *CampaignStore) PublicList() []map[string]any {
	all := s.List()
	out := make([]map[string]any, 0, len(all))
	for i := range all {
		out = append(out, all[i].Public())
	}
	return out
}

func (s *CampaignStore) Get(id string) *Campaign {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.list[id]; ok {
		cp := *c
		return &cp
	}
	return nil
}

// KeyPath returns the keystore path of a campaign.
func (s *CampaignStore) KeyPath(id string) string {
	return filepath.Join(s.dir, id, "release.jks")
}

// Create validates and persists a new campaign, generating its key pair.
func (s *CampaignStore) Create(name, pkg, by string) (*Campaign, error) {
	name = strings.TrimSpace(name)
	if len(name) < 2 || len(name) > 40 {
		return nil, errors.New("nome da campanha deve ter de 2 a 40 caracteres")
	}
	pkg = strings.TrimSpace(strings.ToLower(pkg))
	s.mu.Lock()
	defer s.mu.Unlock()
	if pkg == "" {
		pkg = s.randomPackageLocked()
	}
	if !campaignPackageRe.MatchString(pkg) || len(pkg) > 64 {
		return nil, errors.New("pacote inválido: use minúsculas, pontos e 3 a 5 segmentos (ex.: com.marca.app)")
	}
	if strings.HasPrefix(pkg, "android.") || strings.HasPrefix(pkg, "java.") || pkg == "com.bytrat.core" {
		return nil, errors.New("pacote reservado; escolha outro")
	}
	for _, c := range s.list {
		if c.Package == pkg {
			return nil, errors.New("já existe uma campanha com esse pacote")
		}
	}
	c, err := s.createLocked(name, pkg, by)
	if err != nil {
		return nil, err
	}
	if err := registerFirebasePackage(pkg); err != nil {
		// Without the client entry every Gradle build of this campaign fails.
		delete(s.list, c.ID)
		_ = os.RemoveAll(filepath.Join(s.dir, c.ID))
		return nil, fmt.Errorf("registrar pacote no Firebase: %w", err)
	}
	cp := *c
	return &cp, nil
}

func (s *CampaignStore) createLocked(name, pkg, by string) (*Campaign, error) {
	id := "camp_" + randHex(6)
	pass := randHex(18)
	alias := id
	keyPath := filepath.Join(s.dir, id, "release.jks")
	if err := os.MkdirAll(filepath.Dir(keyPath), 0755); err != nil {
		return nil, err
	}
	if err := generateCampaignKey(keyPath, alias, pass, name); err != nil {
		_ = os.RemoveAll(filepath.Dir(keyPath))
		return nil, err
	}
	// keystore must not be world-readable; keytool creates 0644.
	_ = os.Chmod(keyPath, 0600)
	fp, err := certFingerprint(keyPath, pass)
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(keyPath))
		return nil, err
	}
	now := time.Now().Unix()
	c := &Campaign{
		ID:              id,
		Name:            name,
		Package:         pkg,
		KeyAlias:        alias,
		KeyPass:         pass,
		CertSHA256:      fp,
		CreatedAt:       now,
		CreatedBy:       by,
		NextVersionCode: now,
	}
	if err := s.saveLocked(c); err != nil {
		return nil, err
	}
	s.list[id] = c
	return c, nil
}

// Rename changes only the display name; package and key stay immutable.
func (s *CampaignStore) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	if len(name) < 2 || len(name) > 40 {
		return errors.New("nome da campanha deve ter de 2 a 40 caracteres")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.list[id]
	if !ok {
		return errors.New("campanha não encontrada")
	}
	c.Name = name
	return s.saveLocked(c)
}

// Delete removes the campaign metadata and its keystore. APKs already built
// keep their signature; only future builds of this campaign are affected.
func (s *CampaignStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.list[id]
	if !ok {
		return errors.New("campanha não encontrada")
	}
	if err := os.RemoveAll(filepath.Join(s.dir, id)); err != nil {
		return err
	}
	delete(s.list, id)
	unregisterFirebasePackage(c.Package)
	return nil
}

// AllocateVersionCode reserves the next monotonic versionCode of a campaign.
func (s *CampaignStore) AllocateVersionCode(id string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.list[id]
	if !ok {
		return 0, errors.New("campanha não encontrada")
	}
	now := time.Now().Unix()
	if c.NextVersionCode <= now {
		c.NextVersionCode = now
	}
	if c.NextVersionCode >= 2_100_000_000 {
		return 0, errors.New("versionCode esgotado")
	}
	c.NextVersionCode++
	// Persist immediately: a crash or restart between allocation and build
	// would otherwise reissue the same versionCode and block the in-place
	// update (Android rejects a downgrade).
	if err := s.saveLocked(c); err != nil {
		return 0, err
	}
	return c.NextVersionCode, nil
}

// MarkBuilt bumps the build counters after a successful build.
func (s *CampaignStore) MarkBuilt(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.list[id]; ok {
		c.LastBuiltAt = time.Now().Unix()
		c.BuildCount++
		_ = s.saveLocked(c)
	}
}

// EnsureLoaderPackage returns the campaign's stable loader package. Reusing
// one package per campaign means updates do not leave one loader per build
// installed, all of them with install/QUERY_ALL_PACKAGES.
func (s *CampaignStore) EnsureLoaderPackage(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.list[id]
	if c == nil {
		return "", errors.New("campanha não encontrada")
	}
	if c.LoaderPackage != "" {
		return c.LoaderPackage, nil
	}
	for i := 0; i < 20; i++ {
		pkg := "com." + randomLoaderPackage()
		if campaignPackageRe.MatchString(pkg) {
			c.LoaderPackage = pkg
			return pkg, s.saveLocked(c)
		}
	}
	return "", errors.New("não foi possível gerar pacote do loader")
}

func (s *CampaignStore) saveLocked(c *Campaign) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, c.ID, "campaign.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *CampaignStore) randomPackageLocked() string {
	words := strings.Fields(campaignWords)
	for i := 0; i < 50; i++ {
		pkg := "com." + words[mrand.Intn(len(words))] + "." + words[mrand.Intn(len(words))] + strconv.Itoa(100+mrand.Intn(900))
		// Campaign directories are camp_<hex>, so a package never matches a
		// path; the in-memory list is the collision source.
		used := false
		for _, c := range s.list {
			if c.Package == pkg {
				used = true
				break
			}
		}
		if !used {
			return pkg
		}
	}
	return "com.app" + randHex(4)
}

var firebaseMu sync.Mutex

// firebaseServicesPath is a var so tests can point it at a temp copy instead
// of polluting the real client list.
var firebaseServicesPath = filepath.Join("..", "app", "src", "app", "google-services.json")

// registerFirebasePackage adds a client entry for pkg to the app flavour's
// google-services.json. Without it :app:processAppReleaseGoogleServices fails
// for every campaign whose package is not com.bytrat.app.
func registerFirebasePackage(pkg string) error {
	path := firebaseServicesPath
	firebaseMu.Lock()
	defer firebaseMu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	clients, _ := doc["client"].([]any)
	if len(clients) == 0 {
		return errors.New("google-services.json has no client template")
	}
	for _, raw := range clients {
		c, _ := raw.(map[string]any)
		info, _ := c["client_info"].(map[string]any)
		android, _ := info["android_client_info"].(map[string]any)
		if android["package_name"] == pkg {
			return nil
		}
	}
	tpl, _ := clients[0].(map[string]any)
	clone, _ := json.Marshal(tpl)
	var entry map[string]any
	if err := json.Unmarshal(clone, &entry); err != nil {
		return err
	}
	info, _ := entry["client_info"].(map[string]any)
	android, _ := info["android_client_info"].(map[string]any)
	android["package_name"] = pkg
	doc["client"] = append(clients, entry)
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// unregisterFirebasePackage removes the campaign client entry so deleted
// packages do not accumulate in google-services.json. A missing file or entry
// is not an error (the campaign is already gone).
func unregisterFirebasePackage(pkg string) {
	path := firebaseServicesPath
	firebaseMu.Lock()
	defer firebaseMu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil {
		return
	}
	clients, _ := doc["client"].([]any)
	kept := make([]any, 0, len(clients))
	removed := false
	for _, raw := range clients {
		c, _ := raw.(map[string]any)
		info, _ := c["client_info"].(map[string]any)
		android, _ := info["android_client_info"].(map[string]any)
		if android["package_name"] == pkg {
			removed = true
			continue
		}
		kept = append(kept, raw)
	}
	if !removed {
		return
	}
	doc["client"] = kept
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, out, 0644) != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func findKeytool() (string, error) {
	if p, err := exec.LookPath("keytool"); err == nil {
		return p, nil
	}
	for _, base := range []string{os.Getenv("JAVA_HOME"), "/usr/lib/jvm/default-java"} {
		if base == "" {
			continue
		}
		p := filepath.Join(base, "bin", "keytool")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("keytool não encontrado: instale um JDK ou defina JAVA_HOME")
}

func generateCampaignKey(keystore, alias, pass, name string) error {
	kt, err := findKeytool()
	if err != nil {
		return err
	}
	dname := "CN=" + escapeDname(name) + ", OU=Mobile, O=" + escapeDname(name) + ", L=Sao Paulo, ST=SP, C=BR"
	cmd := exec.Command(kt,
		"-genkeypair", "-noprompt",
		"-keystore", keystore,
		"-storetype", "PKCS12",
		"-storepass", pass,
		"-keypass", pass,
		"-alias", alias,
		"-keyalg", "RSA",
		"-keysize", "4096",
		"-validity", "10950",
		"-dname", dname,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("keytool: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func certFingerprint(keystore, pass string) (string, error) {
	kt, err := findKeytool()
	if err != nil {
		return "", err
	}
	out, err := exec.Command(kt, "-list", "-v", "-keystore", keystore, "-storepass", pass).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("keytool -list: %v: %s", err, strings.TrimSpace(string(out)))
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SHA256:") {
			fp := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(line, "SHA256:")), ":", ""))
			if len(fp) == 64 {
				return fp, nil
			}
		}
	}
	return "", errors.New("não foi possível ler o fingerprint do certificado")
}

// escapeDname escapes an AVA value per RFC 4514 (keytool -dname parser):
// \ , + " < > ; = are special, control chars use hex, and a leading space or
// '#' must be escaped too.
func escapeDname(v string) string {
	var b strings.Builder
	for i, r := range v {
		switch r {
		case '\\', ',', '+', '"', '<', '>', ';', '=':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\0A`)
		case '\r':
			b.WriteString(`\0D`)
		case '\t':
			b.WriteString(`\09`)
		default:
			if (i == 0 && (r == ' ' || r == '#')) || (r == ' ' && i == len(v)-1) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// findAPKSigner locates apksigner in the newest installed build-tools.
func findAPKSigner() (string, error) {
	home := detectAndroidHome()
	if home == "" {
		return "", errors.New("SDK do Android não encontrado")
	}
	roots, err := os.ReadDir(filepath.Join(home, "build-tools"))
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(roots))
	for _, r := range roots {
		if r.IsDir() {
			names = append(names, r.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { return versionLess(names[i], names[j]) })
	for i := len(names) - 1; i >= 0; i-- {
		name := "apksigner"
		if _, err := os.Stat(filepath.Join(home, "build-tools", names[i], name+".bat")); err == nil {
			name += ".bat"
		}
		p := filepath.Join(home, "build-tools", names[i], name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("apksigner não encontrado no SDK")
}

// versionLess orders dotted build-tools versions numerically (35.0.0 < 36.1.0).
func versionLess(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			return na < nb
		}
	}
	return len(pa) < len(pb)
}

// VerifyAPKSignature checks every scheme and that the certificate matches the
// campaign. It aborts the build on any mismatch.
func runTool(path string, args ...string) *exec.Cmd {
	if strings.HasSuffix(strings.ToLower(path), ".bat") {
		return exec.Command("cmd", append([]string{"/c", path}, args...)...)
	}
	return exec.Command(path, args...)
}

func VerifyAPKSignature(apksigner, apkPath, campaignID, expectedSHA string) error {
	verbose, err := runTool(apksigner, "verify", "--verbose", "--min-sdk-version", "21", apkPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("apksigner verify falhou: %s", strings.TrimSpace(string(verbose)))
	}
	for _, scheme := range []string{"v1", "v2", "v3"} {
		if !strings.Contains(string(verbose), "Verified using "+scheme+" scheme") {
			return fmt.Errorf("assinatura %s ausente", scheme)
		}
	}
	out, err := runTool(apksigner, "verify", "--min-sdk-version", "21", "--print-certs", apkPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("apksigner --print-certs falhou: %s", strings.TrimSpace(string(out)))
	}
	got := ""
	m := certDigestRe.FindStringSubmatch(string(out))
	if len(m) > 1 {
		got = strings.ToLower(strings.ReplaceAll(m[1], ":", ""))
	}
	if got == "" {
		return errors.New("nenhum certificado no APK")
	}
	if expectedSHA != "" && got != strings.ToLower(expectedSHA) {
		return fmt.Errorf("certificado %s não corresponde à campanha %s", got, campaignID)
	}
	return nil
}

// findAAPT locates aapt (preferred) or aapt2 in the newest installed
// build-tools. aapt2 does not understand "dump badging" on older releases, so
// aapt is tried first.
func findAAPT() (string, error) {
	home := detectAndroidHome()
	if home == "" {
		return "", errors.New("SDK do Android não encontrado")
	}
	roots, err := os.ReadDir(filepath.Join(home, "build-tools"))
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(roots))
	for _, r := range roots {
		if r.IsDir() {
			names = append(names, r.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { return versionLess(names[i], names[j]) })
	for i := len(names) - 1; i >= 0; i-- {
		for _, name := range []string{"aapt", "aapt2"} {
			p := filepath.Join(home, "build-tools", names[i], name)
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", errors.New("aapt não encontrado no SDK")
}

// APKIdentity is the subset of the manifest we can check cheaply.
type APKIdentity struct {
	Package     string
	VersionCode string
	Label       string
}

var (
	badgingPackageRe = regexp.MustCompile(`package: name='([^']*)' versionCode='([^']*)'`)
	badgingLabelRe   = regexp.MustCompile(`application-label:'(.*)'`)
)

// ReadAPKIdentity reads package, versionCode and label from the APK manifest.
func ReadAPKIdentity(aapt, apkPath string) (APKIdentity, error) {
	out, err := exec.Command(aapt, "dump", "badging", apkPath).CombinedOutput()
	if err != nil {
		return APKIdentity{}, fmt.Errorf("aapt dump badging: %v: %s", err, strings.TrimSpace(string(out)))
	}
	var id APKIdentity
	if m := badgingPackageRe.FindStringSubmatch(string(out)); len(m) > 2 {
		id.Package = m[1]
		id.VersionCode = m[2]
	} else {
		return APKIdentity{}, errors.New("manifesto sem pacote/versionCode")
	}
	if m := badgingLabelRe.FindStringSubmatch(string(out)); len(m) > 1 {
		id.Label = m[1]
	}
	return id, nil
}

// labelMatchesBadging compares the promised label with aapt2's rendering.
// aapt2 dump badging drops literal double quotes (it does not escape them:
// `Cash "X"` becomes `Cash X`), so both sides are normalised the same way.
func labelMatchesBadging(actual, expected string) bool {
	return strings.ReplaceAll(actual, "\"", "") == strings.ReplaceAll(expected, "\"", "")
}

// VerifyAPKIdentity aborts when the packaged APK is not the one the build
// promised: wrong package, wrong versionCode or wrong label. This catches
// Gradle/overlay mistakes that signature checks alone would not.
func VerifyAPKIdentity(aapt, apkPath, expectedPackage, expectedVersionCode, expectedLabel string) error {
	id, err := ReadAPKIdentity(aapt, apkPath)
	if err != nil {
		return err
	}
	if id.Package != expectedPackage {
		return fmt.Errorf("pacote %q, esperado %q", id.Package, expectedPackage)
	}
	if expectedVersionCode != "" && id.VersionCode != expectedVersionCode {
		return fmt.Errorf("versionCode %q, esperado %q", id.VersionCode, expectedVersionCode)
	}
	if expectedLabel != "" && !labelMatchesBadging(id.Label, expectedLabel) {
		return fmt.Errorf("nome %q, esperado %q", id.Label, expectedLabel)
	}
	return nil
}
