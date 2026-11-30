package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// dexBuildProjectDir is the Android project root (the one containing gradlew.bat).
// Resolved once at startup by initDexBuildDir.
var dexBuildProjectDir string

func initDexBuildDir() {
	serverDir, err := filepath.Abs(".")
	if err != nil {
		log.Printf("dex-build: could not determine serverDir: %v", err)
		return
	}
	dexBuildProjectDir = findProjectDir(serverDir)
	log.Printf("dex-build: project root: %s", dexBuildProjectDir)
}

const (
	dexModuleSrcRel  = "dex-module/src/main/java/com/bytrat/core/module"
	dexModuleSrcFile = "MainModule.kt"
	dexModuleOutput  = "dex-module/build/dex-output/classes.dex"
)

const defaultDexSource = `package com.bytrat.core.module

import android.content.Context

class MainModule {
    fun execute(context: Context): String {
        // Write the module code here.
        return "ok"
    }
}
`

// readDexSource returns the current MainModule Kotlin source.
// When the file is missing, it returns the default template.
func readDexSource() string {
	if dexBuildProjectDir == "" {
		return defaultDexSource
	}
	data, err := os.ReadFile(filepath.Join(dexBuildProjectDir, dexModuleSrcRel, dexModuleSrcFile))
	if err != nil {
		return defaultDexSource
	}
	return string(data)
}

// BuildDex writes source to MainModule.kt, runs Gradle :dex-module:buildDex
// and atomically stores the result in data/modules/latest.dex.
// It returns the Gradle output and an error on failure.
func BuildDex(source string) (buildLog string, err error) {
	return buildDex(source, true)
}

// buildDex is the implementation; lock=false when the caller already holds
// gradleMu (the APK build compiles the DEX module in the middle of its run).
func buildDex(source string, lock bool) (buildLog string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("pânico na compilação do DEX: %v", r)
		}
	}()
	if dexBuildProjectDir == "" {
		return "", fmt.Errorf("raiz do projeto não encontrada (gradlew.bat ausente)")
	}
	if lock {
		gradleMu.Lock()
		defer gradleMu.Unlock()
	}

	// Write the source
	srcDir := filepath.Join(dexBuildProjectDir, dexModuleSrcRel)
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		return "", fmt.Errorf("mkdir src: %w", err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, dexModuleSrcFile), []byte(source), 0644); err != nil {
		return "", fmt.Errorf("write source: %w", err)
	}

	// Run Gradle (cmd /c gradlew.bat on Windows)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Decide by OS, not by file presence: the checkout also ships gradlew.bat on
	// Linux and Unix has no cmd.exe. The shell script may lack the execute bit.
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		gradlew := filepath.Join(dexBuildProjectDir, "gradlew.bat")
		cmd = exec.CommandContext(ctx, "cmd", "/c", gradlew, ":dex-module:buildDex", "--no-daemon", "--no-configuration-cache")
	} else {
		gradlew := filepath.Join(dexBuildProjectDir, "gradlew")
		cmd = exec.CommandContext(ctx, "sh", gradlew, ":dex-module:buildDex", "--no-daemon", "--no-configuration-cache")
	}
	cmd.Dir = dexBuildProjectDir

	var buf tailBuffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	if runErr := cmd.Run(); runErr != nil {
		return buf.String(), fmt.Errorf("gradle retornou erro: %w", runErr)
	}

	// Read the DEX from the output directory
	dexOutputPath := filepath.Join(dexBuildProjectDir, dexModuleOutput)
	data, err := os.ReadFile(dexOutputPath)
	if err != nil {
		return buf.String(), fmt.Errorf("leitura do dex-output: %w", err)
	}
	if len(data) < 8 || string(data[:4]) != "dex\n" {
		return buf.String(), fmt.Errorf("magic DEX inválido em %s", dexOutputPath)
	}

	// Atomic write to data/modules/latest.dex
	if err := os.MkdirAll("data/modules", 0755); err != nil {
		return buf.String(), fmt.Errorf("mkdir data/modules: %w", err)
	}
	dexMu.Lock()
	tmp := dexFile + ".tmp"
	writeErr := os.WriteFile(tmp, data, 0644)
	if writeErr == nil {
		writeErr = os.Rename(tmp, dexFile)
		if writeErr != nil {
			_ = os.Remove(tmp)
		}
	}
	dexMu.Unlock()
	if writeErr != nil {
		return buf.String(), fmt.Errorf("salvamento do DEX: %w", writeErr)
	}

	return buf.String(), nil
}

// handleDexBuild POST /api/dex/build
// Accepts JSON {"source":"..."}, compiles the DEX and pushes it to every device.
func handleDexBuild(auth *AuthStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}

		var body struct {
			Source string `json:"source"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		body.Source = strings.TrimSpace(body.Source)
		if body.Source == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "source obrigatório"})
			return
		}

		log.Printf("dex-build: compiling (%d bytes)", len(body.Source))
		buildLog, buildErr := BuildDex(body.Source)
		if buildErr != nil {
			log.Printf("dex-build: error: %v", buildErr)
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error": buildErr.Error(),
				"log":   buildLog,
			})
			return
		}

		online, queued, pushErr := hub.BroadcastDex()
		resp := map[string]any{
			"ok":     true,
			"log":    buildLog,
			"online": online,
			"queued": queued,
		}
		if pushErr != nil {
			resp["push_error"] = pushErr.Error()
		}
		log.Printf("dex-build: done, online=%d queued=%d", online, queued)
		writeJSON(w, http.StatusOK, resp)
	})
}

// handleDexSource (GET /api/dex/source) returns the current Kotlin module source.
func handleDexSource(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		if u := userFromCtx(r); u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"source": readDexSource()})
	})
}

// tailBuffer keeps only the last max bytes of Gradle output.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.max == 0 {
		t.max = 2 << 20
	}
	t.buf.Write(p)
	if t.buf.Len() > t.max {
		b := t.buf.Bytes()
		keep := append([]byte(nil), b[len(b)-t.max:]...)
		t.buf.Reset()
		t.buf.Write(keep)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}
