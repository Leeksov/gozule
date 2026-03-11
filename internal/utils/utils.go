package utils

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"howett.net/plist"
)

var (
	HasZip  = checkCommand("zip")
	HasUnzip = checkCommand("unzip")
)

func checkCommand(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

func ValidateInputs(args *Args) error {
	if !strings.HasSuffix(args.Input, ".app") &&
		!strings.HasSuffix(args.Input, ".ipa") &&
		!strings.HasSuffix(args.Input, ".tipa") {
		return fmt.Errorf("the input file must be an ipa/tipa/app")
	}

	if _, err := os.Stat(args.Input); os.IsNotExist(err) {
		return fmt.Errorf("%s does not exist", args.Input)
	}

	if args.Output != "" {
		if _, err := os.Stat(args.Output); err == nil {
			if !args.Overwrite {
				fmt.Printf("[<] %s already exists, overwrite it? [Y/n] ", args.Output)
				var response string
				fmt.Scanln(&response)
				response = strings.ToLower(strings.TrimSpace(response))
				if response != "y" && response != "yes" && response != "" {
					fmt.Println("[>] quitting.")
					os.Exit(0)
				}
			} else {
				fmt.Printf("[*] %s already exists; overwriting\n", args.Output)
			}
		}
	}

	// Validate files
	if args.Files != nil {
		uniqueFiles := make(map[string]string)
		for _, f := range args.Files {
			f = strings.TrimSuffix(f, "/")
			if _, err := os.Stat(f); os.IsNotExist(err) {
				return fmt.Errorf("\"%s\" does not exist", f)
			}
			base := filepath.Base(f)
			abs, _ := filepath.Abs(f)
			uniqueFiles[base] = abs
		}
		args.FilesMap = uniqueFiles
	}

	if args.MinimumVersion != "" {
		for _, c := range args.MinimumVersion {
			if c != '.' && (c < '0' || c > '9') {
				return fmt.Errorf("invalid OS version: %s", args.MinimumVersion)
			}
		}
	}

	if args.Icon != "" {
		if info, err := os.Stat(args.Icon); os.IsNotExist(err) || info.IsDir() {
			return fmt.Errorf("%s does not exist", args.Icon)
		}
	}

	if args.Plist != "" {
		if info, err := os.Stat(args.Plist); os.IsNotExist(err) || info.IsDir() {
			return fmt.Errorf("%s does not exist", args.Plist)
		}
	}

	if args.Cyan != nil {
		for _, cyan := range args.Cyan {
			if info, err := os.Stat(cyan); os.IsNotExist(err) || info.IsDir() {
				return fmt.Errorf("%s does not exist", cyan)
			}
		}
	}

	if args.Entitlements != "" {
		if info, err := os.Stat(args.Entitlements); os.IsNotExist(err) || info.IsDir() {
			return fmt.Errorf("%s does not exist", args.Entitlements)
		}
		// Try to parse entitlements
		if _, err := LoadPlist(args.Entitlements); err != nil {
			return fmt.Errorf("couldn't parse given entitlements file")
		}
	}

	return nil
}

func GetApp(path, tmpdir string, isIPA bool) (string, error) {
	payload := filepath.Join(tmpdir, "Payload")

	if isIPA {
		fmt.Println("[*] extracting ipa..")

		if HasUnzip {
			cmd := exec.Command("unzip", path, "-d", tmpdir)
			cmd.Stdout = os.Stderr
			if err := cmd.Run(); err != nil {
				return "", fmt.Errorf("failed to extract ipa: %w", err)
			}
		} else {
			r, err := zip.OpenReader(path)
			if err != nil {
				return "", fmt.Errorf("%s is not a zipfile (ipa): %w", path, err)
			}
			defer r.Close()

			hasPayload := false
			hasInfoPlist := false
			for _, f := range r.File {
				if strings.HasPrefix(f.Name, "Payload/") {
					hasPayload = true
				}
				if strings.HasSuffix(f.Name, ".app/Info.plist") {
					hasInfoPlist = true
				}
			}

			if !hasPayload {
				return "", fmt.Errorf("couldn't find Payload, invalid ipa")
			}
			if !hasInfoPlist {
				return "", fmt.Errorf("no Info.plist, invalid app")
			}

			for _, f := range r.File {
				fpath := filepath.Join(tmpdir, f.Name)
				if f.FileInfo().IsDir() {
					os.MkdirAll(fpath, os.ModePerm)
					continue
				}

				os.MkdirAll(filepath.Dir(fpath), os.ModePerm)
				rc, err := f.Open()
				if err != nil {
					continue
				}

				outFile, err := os.Create(fpath)
				if err != nil {
					rc.Close()
					continue
				}

				io.Copy(outFile, rc)
				outFile.Close()
				rc.Close()
			}
		}

		apps, _ := filepath.Glob(filepath.Join(payload, "*.app"))
		if len(apps) == 0 {
			return "", fmt.Errorf("couldn't find app folder, invalid ipa")
		}

		fmt.Println("[*] extracted ipa")
		return apps[0], nil
	} else {
		if _, err := os.Stat(filepath.Join(path, "Info.plist")); os.IsNotExist(err) {
			return "", fmt.Errorf("no Info.plist, invalid app")
		}

		fmt.Println("[*] copying app..")
		app := filepath.Join(payload, filepath.Base(path))
		if err := CopyDir(path, app); err != nil {
			return "", err
		}
		fmt.Println("[*] copied app")
		return app, nil
	}
}

func GetToolsDir() (string, string, error) {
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

func DeleteIfExists(path string) bool {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return false
	}

	info, _ := os.Stat(path)
	if info.IsDir() {
		os.RemoveAll(path)
	} else {
		os.Remove(path)
	}

	fmt.Printf("[?] %s already existed, replacing\n", filepath.Base(path))
	return true
}

func ExtractDeb(deb string, tweaks map[string]string, tmpdir string) error {
	t2 := filepath.Join(tmpdir, fmt.Sprintf("deb-%d", len(tweaks)))
	os.MkdirAll(t2, os.ModePerm)

	var tool *exec.Cmd
	if runtime.GOOS == "linux" {
		tool = exec.Command("ar", "-x", deb, fmt.Sprintf("--output=%s", t2))
	} else if runtime.GOOS == "ios" || runtime.GOOS == "darwin" {
		oldDir, _ := os.Getwd()
		os.Chdir(t2)
		defer os.Chdir(oldDir)
		tool = exec.Command("ar", "-x", deb)
	} else {
		tool = exec.Command("tar", "-xf", deb, fmt.Sprintf("--directory=%s", t2))
	}

	if err := tool.Run(); err != nil {
		return fmt.Errorf("couldn't extract %s: %w", filepath.Base(deb), err)
	}

	dataTars, _ := filepath.Glob(filepath.Join(t2, "data.*"))
	if len(dataTars) == 0 {
		return fmt.Errorf("no data.tar found in %s", filepath.Base(deb))
	}

	dataTar := dataTars[0]
	tarCmd := exec.Command("tar", "-xf", dataTar, fmt.Sprintf("--directory=%s", t2))
	if err := tarCmd.Run(); err != nil {
		return fmt.Errorf("failed to extract data.tar: %w", err)
	}

	// Find dylibs, appex, bundles, frameworks
	filepath.Walk(t2, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		base := filepath.Base(path)
		if info.IsDir() {
			return nil
		}

		if strings.HasSuffix(path, ".dylib") ||
			strings.HasSuffix(path, ".appex") ||
			strings.HasSuffix(path, ".bundle") ||
			strings.HasSuffix(path, ".framework") {
			// Check for symlinks and nested bundles/frameworks
			if info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			if strings.Count(path, ".bundle") > 1 || strings.Count(path, ".framework") > 1 {
				return nil
			}

			tweaks[base] = path
		}

		return nil
	})

	fmt.Printf("[*] extracted %s\n", filepath.Base(deb))
	delete(tweaks, filepath.Base(deb))
	return nil
}

func MakeIPA(tmpdir, output string, level int) error {
	oldDir, _ := os.Getwd()
	os.Chdir(tmpdir)
	defer os.Chdir(oldDir)

	if HasZip {
		os.Remove(output)
		cmd := exec.Command("zip", fmt.Sprintf("-%d", level), "-r", output, "Payload", "-x", "*/.*")
		cmd.Stdout = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	} else {
		zf, err := os.Create(output)
		if err != nil {
			return err
		}
		defer zf.Close()

		zw := zip.NewWriter(zf)
		defer zw.Close()

		filepath.Walk("Payload", func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}

			if strings.HasPrefix(filepath.Base(path), ".") {
				return nil
			}

			relPath, _ := filepath.Rel(".", path)
			if info.IsDir() {
				zw.CreateHeader(&zip.FileHeader{
					Name:   relPath + "/",
					Method: zip.Deflate,
				})
				return nil
			}

			w, _ := zw.CreateHeader(&zip.FileHeader{
				Name:   relPath,
				Method: zip.Deflate,
			})

			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer f.Close()

			io.Copy(w, f)
			return nil
		})
	}

	return nil
}

func ParseCyans(args map[string]interface{}, tmpdir string) error {
	cyans := args["cyan"].([]string)
	for ind, cyan := range cyans {
		fmt.Printf("[*] parsing %s ..\n", filepath.Base(cyan))

		r, err := zip.OpenReader(cyan)
		if err != nil {
			return err
		}

		dotPath := filepath.Join(tmpdir, fmt.Sprintf("cyan-%d", ind))
		os.MkdirAll(dotPath, os.ModePerm)

		var config map[string]interface{}
		for _, f := range r.File {
			if f.Name == "config.json" {
				rc, _ := f.Open()
				json.NewDecoder(rc).Decode(&config)
				rc.Close()
				break
			}
		}

		if files, ok := config["f"].(bool); ok && files {
			for _, f := range r.File {
				if strings.HasPrefix(f.Name, "inject/") {
					fpath := filepath.Join(dotPath, f.Name)
					os.MkdirAll(filepath.Dir(fpath), os.ModePerm)

					rc, _ := f.Open()
					out, _ := os.Create(fpath)
					io.Copy(out, rc)
					out.Close()
					rc.Close()
				}
			}

			if args["f"] == nil {
				args["f"] = make(map[string]string)
			}
			filesMap := args["f"].(map[string]string)
			filepath.Walk(filepath.Join(dotPath, "inject"), func(path string, info os.FileInfo, err error) error {
				if !info.IsDir() {
					filesMap[info.Name()] = path
				}
				return nil
			})
			delete(config, "f")
		}

		if icon, ok := config["k"].(bool); ok && icon {
			for _, f := range r.File {
				if f.Name == "icon.idk" {
					fpath := filepath.Join(dotPath, "icon.idk")
					rc, _ := f.Open()
					out, _ := os.Create(fpath)
					io.Copy(out, rc)
					out.Close()
					rc.Close()
					args["k"] = fpath
					break
				}
			}
			delete(config, "k")
		}

		if plist, ok := config["l"].(bool); ok && plist {
			for _, f := range r.File {
				if f.Name == "merge.plist" {
					fpath := filepath.Join(dotPath, "merge.plist")
					rc, _ := f.Open()
					out, _ := os.Create(fpath)
					io.Copy(out, rc)
					out.Close()
					rc.Close()
					args["l"] = fpath
					break
				}
			}
			delete(config, "l")
		}

		if ent, ok := config["x"].(bool); ok && ent {
			for _, f := range r.File {
				if f.Name == "new.entitlements" {
					fpath := filepath.Join(dotPath, "new.entitlements")
					rc, _ := f.Open()
					out, _ := os.Create(fpath)
					io.Copy(out, rc)
					out.Close()
					rc.Close()
					args["x"] = fpath
					break
				}
			}
			delete(config, "x")
		}

		for k, v := range config {
			args[k] = v
		}

		r.Close()
	}

	return nil
}

func LoadPlist(path string) (map[string]interface{}, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var data map[string]interface{}
	decoder := plist.NewDecoder(f)
	if err := decoder.Decode(&data); err != nil {
		return nil, err
	}

	return data, nil
}

func SavePlist(path string, data map[string]interface{}) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	encoder := plist.NewEncoder(f)
	return encoder.Encode(data)
}

func CopyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, _ := filepath.Rel(src, path)
		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(dstPath, info.Mode())
		}

		srcFile, err := os.Open(path)
		if err != nil {
			return err
		}
		defer srcFile.Close()

		dstFile, err := os.Create(dstPath)
		if err != nil {
			return err
		}
		defer dstFile.Close()

		_, err = io.Copy(dstFile, srcFile)
		return err
	})
}

func CopyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

type Args struct {
	Input                string
	Output               string
	Cyan                 []string
	Files                []string
	FilesMap             map[string]string
	Name                 string
	Version              string
	BundleID             string
	MinimumVersion       string
	Icon                 string
	Plist                string
	Entitlements         string
	RemoveSupportedDevices bool
	NoWatch              bool
	EnableDocuments      bool
	Fakesign             bool
	Thin                 bool
	RemoveExtensions     bool
	RemoveEncrypted      bool
	Compress             int
	IgnoreEncrypted      bool
	Overwrite            bool
}
