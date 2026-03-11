package types

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"crypto/rand"
	"encoding/hex"
)

type AppBundle struct {
	Path              string
	Plist             *Plist
	Executable        *MainExecutable
	CachedExecutables []string
}

func NewAppBundle(path string) (*AppBundle, error) {
	plistPath := filepath.Join(path, "Info.plist")
	plist, err := NewPlist(plistPath, path, true)
	if err != nil {
		return nil, err
	}

	execName := plist.Get("CFBundleExecutable")
	if execName == nil {
		return nil, fmt.Errorf("CFBundleExecutable not found")
	}

	execPath := filepath.Join(path, execName.(string))
	executable, err := NewMainExecutable(execPath, path)
	if err != nil {
		return nil, err
	}

	return &AppBundle{
		Path:       path,
		Plist:      plist,
		Executable: executable,
	}, nil
}

func (ab *AppBundle) Remove(names ...string) bool {
	existed := false

	for _, name := range names {
		var path string
		if strings.Contains(name, ab.Path) {
			path = name
		} else {
			path = filepath.Join(ab.Path, name)
		}

		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}

		if info, _ := os.Stat(path); info != nil && info.IsDir() {
			os.RemoveAll(path)
		} else {
			os.Remove(path)
		}

		existed = true
	}

	return existed
}

func (ab *AppBundle) RemoveWatchApps() {
	if ab.Remove("Watch", "WatchKit", "com.apple.WatchPlaceholder") {
		fmt.Println("[*] removed watch app")
	} else {
		fmt.Println("[?] watch app not present")
	}
}

func (ab *AppBundle) GetExecutables() []string {
	executables := []string{}

	filepath.Walk(ab.Path, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if strings.HasSuffix(path, ".dylib") ||
			strings.HasSuffix(path, ".appex") ||
			strings.HasSuffix(path, ".framework") {
			executables = append(executables, path)
		}

		return nil
	})

	return executables
}

func (ab *AppBundle) MassOperate(op, funcName string) {
	if ab.CachedExecutables == nil {
		ab.CachedExecutables = ab.GetExecutables()
	}

	count := 0
	if funcName == "fakesign" {
		if ab.Executable.Fakesign() {
			count++
		}
	} else if funcName == "thin" {
		if ab.Executable.Thin() {
			count++
		}
	}

	for _, ts := range ab.CachedExecutables {
		var call bool
		if strings.HasSuffix(ts, ".dylib") {
			e, _ := NewExecutable(ts)
			if funcName == "fakesign" {
				call = e.Fakesign()
			} else {
				call = e.Thin()
			}
		} else {
			plPath := filepath.Join(ts, "Info.plist")
			if pl, err := NewPlist(plPath, "", false); err == nil && pl.Success {
				execName := pl.Get("CFBundleExecutable")
				if execName != nil {
					execPath := filepath.Join(ts, execName.(string))
					if e, err := NewExecutable(execPath); err == nil {
						if funcName == "fakesign" {
							call = e.Fakesign()
						} else {
							call = e.Thin()
						}
					}
				}
			}
		}

		if call {
			count++
		}
	}

	fmt.Printf("[*] %s \033[96m%d\033[0m item(s)\n", op, count)
}

func (ab *AppBundle) FakesignAll() {
	ab.MassOperate("fakesigned", "fakesign")
}

func (ab *AppBundle) ThinAll() {
	ab.MassOperate("thinned", "thin")
}

func (ab *AppBundle) RemoveAllExtensions() {
	if ab.Remove("Extensions", "PlugIns") {
		fmt.Println("[*] removed app extensions")
	} else {
		fmt.Println("[?] no app extensions")
	}
}

func (ab *AppBundle) RemoveEncryptedExtensions() {
	removed := []string{}

	plugins, _ := filepath.Glob(filepath.Join(ab.Path, "*", "*.appex"))
	for _, plugin := range plugins {
		bundle, err := NewAppBundle(plugin)
		if err != nil {
			continue
		}

		if bundle.Executable.IsEncrypted() {
			ab.Remove(plugin)
			removed = append(removed, bundle.Executable.BaseName)
		}
	}

	if len(removed) == 0 {
		fmt.Println("[?] no encrypted plugins")
	} else {
		fmt.Printf("[*] removed encrypted plugins: %s\n", strings.Join(removed, ", "))
	}
}

func (ab *AppBundle) ChangeIcon(path, tmpdir string) {
	// Icon changing requires image processing
	// For now, we'll skip this functionality or require external tool
	fmt.Println("[?] icon changing requires image processing library, skipping")
	// TODO: Implement icon changing with image library
}

func randomHex(n int) string {
	bytes := make([]byte, n)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
