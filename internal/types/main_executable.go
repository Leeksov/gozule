package types

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/asdfzxcvbn/pyzule-rw/internal/utils"
)

type MainExecutable struct {
	*Executable
	BundlePath string
	InjFunc    func(string) error
}

func NewMainExecutable(path, bundlePath string) (*MainExecutable, error) {
	exe, err := NewExecutable(path)
	if err != nil {
		return nil, err
	}

	me := &MainExecutable{
		Executable: exe,
		BundlePath: bundlePath,
	}

	if _, err := os.Stat(me.InsertDylib); err == nil {
		me.InjFunc = me.IdylInject
	} else {
		me.InjFunc = me.LiefInject
	}

	return me, nil
}

func (me *MainExecutable) Inject(tweaks map[string]string, tmpdir string) error {
	entPath := filepath.Join(me.BundlePath, "cyan.entitlements")
	pluginsDir := filepath.Join(me.BundlePath, "PlugIns")
	frameworksDir := filepath.Join(me.BundlePath, "Frameworks")

	hasEntitlements := me.WriteEntitlements(entPath)

	me.RemoveSignature()

	hasAppex := false
	hasDebDylibFramework := false
	for _, t := range tweaks {
		if strings.HasSuffix(t, ".appex") {
			hasAppex = true
		}
		if strings.HasSuffix(t, ".deb") ||
			strings.HasSuffix(t, ".dylib") ||
			strings.HasSuffix(t, ".framework") {
			hasDebDylibFramework = true
		}
	}

	if hasAppex {
		os.MkdirAll(pluginsDir, os.ModePerm)
	}

	if hasDebDylibFramework {
		os.MkdirAll(frameworksDir, os.ModePerm)
		cmd := exec.Command(me.InstallNameTool, "-add_rpath", "@executable_path/Frameworks", me.Path)
		cmd.Stderr = nil
		cmd.Run()
	}

	// Extract DEBs
	cwd, _ := os.Getwd()
	tweaksCopy := make(map[string]string)
	for k, v := range tweaks {
		tweaksCopy[k] = v
	}
	for bn, path := range tweaksCopy {
		if strings.HasSuffix(bn, ".deb") {
			if err := utils.ExtractDeb(path, tweaks, tmpdir); err != nil {
				return err
			}
		}
	}
	os.Chdir(cwd)

	needed := make(map[string]bool)

	// Inject/fix user things
	for bn, path := range tweaks {
		if info, _ := os.Lstat(path); info != nil && info.Mode()&os.ModeSymlink != 0 {
			continue
		}

		if strings.HasSuffix(bn, ".appex") {
			fpath := filepath.Join(pluginsDir, bn)
			existed := utils.DeleteIfExists(fpath)
			utils.CopyDir(path, fpath)
			if !existed {
				fmt.Printf("[*] injected %s\n", bn)
			}
		} else if strings.HasSuffix(bn, ".dylib") {
			tmpPath := filepath.Join(tmpdir, bn)
			utils.CopyFile(path, tmpPath)

			e, _ := NewExecutable(tmpPath)
			e.FixCommonDependencies(needed)
			e.FixDependencies(tweaks)

			fpath := filepath.Join(frameworksDir, bn)
			existed := utils.DeleteIfExists(fpath)
			me.InjFunc(fmt.Sprintf("@rpath/%s", bn))
			os.Rename(tmpPath, fpath)
			if !existed {
				fmt.Printf("[*] injected %s\n", bn)
			}
		} else if strings.HasSuffix(bn, ".framework") {
			fpath := filepath.Join(frameworksDir, bn)
			existed := utils.DeleteIfExists(fpath)
			me.InjFunc(fmt.Sprintf("@rpath/%s/%s", bn, bn[:len(bn)-10]))
			utils.CopyDir(path, fpath)
			if !existed {
				fmt.Printf("[*] injected %s\n", bn)
			}
		} else {
			fpath := filepath.Join(me.BundlePath, bn)
			existed := utils.DeleteIfExists(fpath)
			if info, _ := os.Stat(path); info != nil && info.IsDir() {
				utils.CopyDir(path, fpath)
			} else {
				utils.CopyFile(path, fpath)
			}
			if !existed {
				fmt.Printf("[*] injected %s\n", bn)
			}
		}
	}

	// Orion has a weak dependency to substrate
	if needed["orion."] {
		needed["substrate."] = true
	}

	for missing := range needed {
		real := CommonDeps[missing]["name"]
		ip := filepath.Join(frameworksDir, real)
		existed := utils.DeleteIfExists(ip)
		extrasPath := filepath.Join(me.InstallDir, "cyan", "extras", real)
		utils.CopyDir(extrasPath, ip)

		if !existed {
			fmt.Printf("[*] auto-injected %s\n", real)
		}
	}

	if hasEntitlements {
		me.SignWithEntitlements(entPath)
		fmt.Println("[*] restored entitlements")
	}

	return nil
}

func (me *MainExecutable) WriteEntitlements(output string) bool {
	cmd := exec.Command(me.Ldid, "-e", me.Path)
	outputBytes, _ := cmd.Output()

	if len(outputBytes) == 0 {
		return false
	}

	os.WriteFile(output, outputBytes, 0644)
	return true
}

func (me *MainExecutable) MergeEntitlements(entitlements string) {
	if me.SignWithEntitlements(entitlements) {
		fmt.Println("[*] merged new entitlements")
	} else {
		fmt.Println("[!] failed to merge new entitlements, are they valid?")
	}
}

func (me *MainExecutable) SignWithEntitlements(entitlements string) bool {
	zeroReqs := filepath.Join(me.InstallDir, "cyan", "extras", "zero.requirements")
	cmd := exec.Command(me.Ldid,
		fmt.Sprintf("-S%s", entitlements),
		"-M", "-Cadhoc",
		fmt.Sprintf("-Q%s", zeroReqs),
		me.Path)
	return cmd.Run() == nil
}

func (me *MainExecutable) IdylInject(cmd string) error {
	proc := exec.Command(me.InsertDylib,
		"--weak", "--inplace", "--all-yes",
		cmd, me.Path)
	output, err := proc.CombinedOutput()
	if err != nil {
		return fmt.Errorf("couldn't add LC (insert_dylib), error:\n%s", string(output))
	}
	return nil
}

func (me *MainExecutable) LiefInject(cmd string) error {
	// LIEF injection would require the lief library
	// For now, we'll use insert_dylib if available
	return fmt.Errorf("LIEF injection not implemented in Go version, please ensure insert_dylib is available")
}
