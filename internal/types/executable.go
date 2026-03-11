package types

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Executable struct {
	Path         string
	BaseName     string
	InstallDir   string
	SpecificDir  string
	InstallNameTool string
	Ldid         string
	Lipo         string
	Otool        string
	InsertDylib  string
}

var (
	Starters = []string{"/Library/", "/usr/lib/", "@"}
	CommonDeps = map[string]map[string]string{
		"substrate.": {
			"name": "CydiaSubstrate.framework",
			"path": "@rpath/CydiaSubstrate.framework/CydiaSubstrate",
		},
		"orion.": {
			"name": "Orion.framework",
			"path": "@rpath/Orion.framework/Orion",
		},
		"cephei.": {
			"name": "Cephei.framework",
			"path": "@rpath/Cephei.framework/Cephei",
		},
		"cepheiui.": {
			"name": "CepheiUI.framework",
			"path": "@rpath/CepheiUI.framework/CepheiUI",
		},
		"cepheiprefs.": {
			"name": "CepheiPrefs.framework",
			"path": "@rpath/CepheiPrefs.framework/CepheiPrefs",
		},
	}
)

func NewExecutable(path string) (*Executable, error) {
	if info, err := os.Stat(path); os.IsNotExist(err) || info.IsDir() {
		return nil, fmt.Errorf("%s does not exist (executable)", path)
	}

	installDir, specificDir, err := getToolsDir()
	if err != nil {
		return nil, err
	}

	e := &Executable{
		Path:        path,
		BaseName:    filepath.Base(path),
		InstallDir:  installDir,
		SpecificDir: specificDir,
		InstallNameTool: filepath.Join(specificDir, "install_name_tool"),
		Ldid:        filepath.Join(specificDir, "ldid"),
		Lipo:        filepath.Join(specificDir, "lipo"),
		Otool:       filepath.Join(specificDir, "otool"),
		InsertDylib: filepath.Join(specificDir, "insert_dylib"),
	}

	return e, nil
}

func getToolsDir() (string, string, error) {
	mach := runtime.GOARCH
	system := runtime.GOOS
	if mach == "arm64" && system == "ios" {
		mach = "iOS"
	}

	// Map GOARCH to directory names (amd64 -> x86_64 for Linux)
	machDirs := []string{mach}
	if mach == "amd64" && system == "linux" {
		machDirs = append(machDirs, "x86_64")
	} else if mach == "arm64" && system == "linux" {
		machDirs = append(machDirs, "aarch64")
	}

	// Map GOOS to directory names (check both lowercase and capitalized variants)
	systemDirs := []string{system}
	if system == "linux" {
		systemDirs = append(systemDirs, "Linux")
	} else if system == "darwin" {
		systemDirs = append(systemDirs, "Darwin", "macOS")
	}

	// Try to get install directory from executable path or use current working directory
	execPath, err := os.Executable()
	var installDir string
	if err == nil {
		installDir = filepath.Dir(filepath.Dir(execPath))
	} else {
		// Fallback: try to find cyan directory relative to current working directory
		cwd, _ := os.Getwd()
		installDir = cwd
	}

	// Try common locations - check relative to current dir first, then absolute paths
	var possibleDirs []string
	for _, systemDir := range systemDirs {
		for _, machDir := range machDirs {
			possibleDirs = append(possibleDirs,
				// Check cmd/cyan/tools/ first (project structure)
				filepath.Join(installDir, "cmd", "cyan", "tools", systemDir, machDir),
				filepath.Join(".", "cmd", "cyan", "tools", systemDir, machDir),
				// Check cyan/tools/ (legacy/alternative locations)
				filepath.Join(installDir, "cyan", "tools", systemDir, machDir),
				filepath.Join(".", "cyan", "tools", systemDir, machDir),
				// Check system-wide locations
				filepath.Join("/usr/local/lib/cyan", "tools", systemDir, machDir),
				filepath.Join("/opt/cyan", "tools", systemDir, machDir),
			)
		}
	}

	var specificDir string
	var foundInstallDir string
	for _, dir := range possibleDirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			specificDir = dir
			// Calculate installDir from the found tools directory
			// For cmd/cyan/tools/OS/ARCH -> go up 4 levels to project root
			// For cyan/tools/OS/ARCH -> go up 2 levels to project root
			normalizedDir := strings.ReplaceAll(dir, "\\", "/")
			if strings.Contains(normalizedDir, "/cmd/cyan/tools/") || strings.Contains(normalizedDir, "cmd/cyan/tools") {
				foundInstallDir = filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(dir))))
			} else {
				foundInstallDir = filepath.Dir(filepath.Dir(dir))
			}
			break
		}
	}

	if specificDir == "" {
		checkedDirs := possibleDirs
		if len(checkedDirs) > 8 {
			checkedDirs = checkedDirs[:8]
		}
		return "", "", fmt.Errorf("cyan tools directory not found for %s %s\nChecked locations:\n  %s\n\nPlease ensure the cyan/tools/ directory exists with the required tools (ldid, otool, install_name_tool, lipo, insert_dylib).\nSee README.md for installation instructions.", system, mach, strings.Join(checkedDirs, "\n  "))
	}

	return foundInstallDir, specificDir, nil
}

func (e *Executable) IsEncrypted() bool {
	cmd := exec.Command(e.Otool, "-l", e.Path)
	output, _ := cmd.Output()
	return strings.Contains(string(output), "cryptid 1")
}

func (e *Executable) RemoveSignature() {
	cmd := exec.Command(e.Ldid, "-R", e.Path)
	cmd.Stderr = nil
	cmd.Run()
}

func (e *Executable) Fakesign() bool {
	cmd := exec.Command(e.Ldid, "-S", "-M", e.Path)
	return cmd.Run() == nil
}

func (e *Executable) Thin() bool {
	tmpPath := e.Path + ".tmp"
	cmd := exec.Command(e.Lipo, "-thin", "arm64", e.Path, "-output", tmpPath)
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return false
	}
	os.Rename(tmpPath, e.Path)
	return true
}

func (e *Executable) ChangeDependency(old, new string) {
	cmd := exec.Command(e.InstallNameTool, "-change", old, new, e.Path)
	cmd.Stderr = nil
	cmd.Run()
}

func (e *Executable) FixCommonDependencies(needed map[string]bool) {
	e.RemoveSignature()

	deps := e.GetDependencies()
	for _, dep := range deps {
		for common, info := range CommonDeps {
			if strings.Contains(strings.ToLower(dep), common) {
				needed[common] = true

				if dep != info["path"] {
					e.ChangeDependency(dep, info["path"])
					fmt.Printf("[*] fixed common dependency in %s: %s -> %s\n",
						e.BaseName, dep, info["path"])
				}
			}
		}
	}
}

func (e *Executable) FixDependencies(tweaks map[string]string) {
	deps := e.GetDependencies()
	for _, dep := range deps {
		for cname, _ := range tweaks {
			if strings.Contains(dep, cname) {
				var npath string
				if strings.HasSuffix(cname, ".framework") {
					npath = fmt.Sprintf("@rpath/%s/%s", cname, cname[:len(cname)-10])
				} else {
					npath = fmt.Sprintf("@rpath/%s", cname)
				}

				if dep != npath {
					e.ChangeDependency(dep, npath)
					fmt.Printf("[*] fixed dependency in %s: %s -> %s\n",
						e.BaseName, dep, npath)
				}
			}
		}
	}
}

func (e *Executable) GetDependencies() []string {
	cmd := exec.Command(e.Otool, "-L", e.Path)
	output, _ := cmd.Output()

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 3 {
		return []string{}
	}

	deps := []string{}
	for _, line := range lines[2:] {
		if strings.Contains(line, "(architecture ") {
			break
		}

		for _, starter := range Starters {
			if strings.HasPrefix(strings.TrimSpace(line), starter) {
				parts := strings.Fields(line)
				if len(parts) > 0 {
					deps = append(deps, parts[0])
				}
				break
			}
		}
	}

	return deps
}
