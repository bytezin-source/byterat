package main

import "testing"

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
