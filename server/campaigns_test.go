package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBadgingPackageRe(t *testing.T) {
	line := "package: name='com.postoteste.app' versionCode='42' versionName='1.0' platformBuildVersionName='14'"
	m := badgingPackageRe.FindStringSubmatch(line)
	if len(m) < 3 || m[1] != "com.postoteste.app" || m[2] != "42" {
		t.Fatalf("unexpected match: %#v", m)
	}
}

func TestBadgingLabelReKeepsApostrophes(t *testing.T) {
	line := "application-label:'D'Ávila Bank'"
	m := badgingLabelRe.FindStringSubmatch(line)
	if len(m) < 2 || m[1] != "D'Ávila Bank" {
		t.Fatalf("unexpected match: %#v", m)
	}
}

// Two concurrent creates without an explicit package used to iterate s.list
// outside the lock while another create wrote it (fatal map race).
// isolateFirebase points the registrar at a temp copy so tests never add
// clients to the tracked google-services.json.
func isolateFirebase(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(firebaseServicesPath)
	if err != nil {
		t.Skipf("google-services.json indisponível: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "google-services.json")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		t.Fatal(err)
	}
	old := firebaseServicesPath
	firebaseServicesPath = tmp
	t.Cleanup(func() { firebaseServicesPath = old })
}

func TestCampaignCreateConcurrent(t *testing.T) {
	isolateFirebase(t)
	s := NewCampaignStore(t.TempDir())
	base := len(s.List())
	const n = 8
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			_, err := s.Create("concorrente", "", "tester")
			errs <- err
		}()
	}
	ok := 0
	for i := 0; i < n; i++ {
		if err := <-errs; err == nil {
			ok++
		}
	}
	if ok != n {
		t.Fatalf("only %d/%d concurrent creates succeeded", ok, n)
	}
	if got := len(s.List()); got != base+n {
		t.Fatalf("list has %d campaigns, want %d", got, base+n)
	}
}

func firebaseHasPkg(t *testing.T, pkg string) bool {
	t.Helper()
	data, err := os.ReadFile(firebaseServicesPath)
	if err != nil {
		t.Skipf("google-services.json indisponível: %v", err)
	}
	var doc struct {
		Client []struct {
			Info struct {
				Android struct {
					Package string `json:"package_name"`
				} `json:"android_client_info"`
			} `json:"client_info"`
		} `json:"client"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, c := range doc.Client {
		if c.Info.Android.Package == pkg {
			return true
		}
	}
	return false
}

func TestCampaignDeletePrunesFirebaseClient(t *testing.T) {
	isolateFirebase(t)
	s := NewCampaignStore(t.TempDir())
	pkg := "com.tst.t" + randHex(4)
	c, err := s.Create("prune", pkg, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if !firebaseHasPkg(t, pkg) {
		t.Fatal("client entry not created")
	}
	if err := s.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
	if firebaseHasPkg(t, pkg) {
		t.Fatal("client entry survived delete")
	}
}

func TestEscapeDnameCoversRFC4514(t *testing.T) {
	got := escapeDname(`A+B;C<D>E"F,G=H\I`)
	want := `A\+B\;C\<D\>E\"F\,G\=H\\I`
	if got != want {
		t.Fatalf("escapeDname = %q, want %q", got, want)
	}
	if got := escapeDname("#x"); got != `\#x` {
		t.Fatalf("leading # = %q", got)
	}
	if got := escapeDname(" x"); got != `\ x` {
		t.Fatalf("leading space = %q", got)
	}
}

// keytool's AVA parser rejected + ; < > in campaign names before the escape.
func TestCampaignCreateAcceptsSpecialDname(t *testing.T) {
	isolateFirebase(t)
	s := NewCampaignStore(t.TempDir())
	for _, name := range []string{"Teste+Plus", "A;B<C>", `Asa "Delta"`} {
		c, err := s.Create(name, "", "tester")
		if err != nil {
			t.Fatalf("create %q: %v", name, err)
		}
		if c.CertSHA256 == "" {
			t.Fatalf("no certificate for %q", name)
		}
	}
}

func TestBadgingLabelDropsDoubleQuotes(t *testing.T) {
	line := `application-label:'Teste + ; < >  ='`
	m := badgingLabelRe.FindStringSubmatch(line)
	if len(m) < 2 {
		t.Fatalf("unexpected match: %#v", m)
	}
	if !labelMatchesBadging(m[1], `Teste + ; < > " =`) {
		t.Fatalf("label com aspas não casou: %q", m[1])
	}
	if labelMatchesBadging(m[1], "Outro") {
		t.Fatal("label diferente casou")
	}
}

func TestCampaignLoaderPackageIsStable(t *testing.T) {
	isolateFirebase(t)
	s := NewCampaignStore(t.TempDir())
	c, err := s.Create("loader", "com.loader.test", "owner")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.EnsureLoaderPackage(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.EnsureLoaderPackage(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || first != second {
		t.Fatalf("loader package changed: %q -> %q", first, second)
	}
	if !campaignPackageRe.MatchString(first) {
		t.Fatalf("invalid loader package: %q", first)
	}
}
