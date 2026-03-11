package types

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

type Plist struct {
	Path    string
	AppPath string
	Data    map[string]interface{}
	Success bool
}

func NewPlist(path, appPath string, throw bool) (*Plist, error) {
	p := &Plist{
		Path:    path,
		AppPath: appPath,
		Data:    make(map[string]interface{}),
		Success: false,
	}

	f, err := os.Open(path)
	if err != nil {
		if throw {
			return nil, fmt.Errorf("couldn't read %s: %w", path, err)
		}
		return p, nil
	}
	defer f.Close()

	decoder := plist.NewDecoder(f)
	if err := decoder.Decode(&p.Data); err != nil {
		if throw {
			return nil, fmt.Errorf("couldn't read %s: %w", path, err)
		}
		return p, nil
	}

	p.Success = true
	return p, nil
}

func (p *Plist) Get(key string) interface{} {
	return p.Data[key]
}

func (p *Plist) Set(key string, val interface{}) {
	p.Data[key] = val
}

func (p *Plist) Contains(key string) bool {
	_, ok := p.Data[key]
	return ok
}

func (p *Plist) Save() error {
	f, err := os.Create(p.Path)
	if err != nil {
		return err
	}
	defer f.Close()

	encoder := plist.NewEncoder(f)
	return encoder.Encode(p.Data)
}

func (p *Plist) Remove(key string) bool {
	if _, ok := p.Data[key]; !ok {
		return false
	}
	delete(p.Data, key)
	p.Save()
	return true
}

func (p *Plist) Change(val interface{}, keys ...string) bool {
	allSame := true
	for _, key := range keys {
		if p.Data[key] != val {
			allSame = false
			break
		}
	}

	if allSame {
		return false
	}

	for _, key := range keys {
		p.Data[key] = val
	}

	p.Save()
	return true
}

func (p *Plist) RemoveUISD() {
	if p.Remove("UISupportedDevices") {
		fmt.Println("[*] removed UISupportedDevices")
	} else {
		fmt.Println("[?] no UISupportedDevices")
	}
}

func (p *Plist) EnableDocuments() {
	c1 := p.Change(true, "UISupportsDocumentBrowser")
	c2 := p.Change(true, "UIFileSharingEnabled")

	if c1 || c2 {
		fmt.Println("[*] enabled documents support")
	} else {
		fmt.Println("[?] documents support was already enabled")
	}
}

func (p *Plist) ChangeName(name string) {
	if p.Change(name, "CFBundleName", "CFBundleDisplayName") {
		fmt.Printf("[*] changed name to \"%s\"\n", name)
		changed := 0

		lprojs, _ := filepath.Glob(filepath.Join(p.AppPath, "*.lproj"))
		for _, lproj := range lprojs {
			plPath := filepath.Join(lproj, "InfoPlist.strings")
			if pl, err := NewPlist(plPath, "", false); err == nil && pl.Success {
				pl.Change(name, "CFBundleName", "CFBundleDisplayName")
				pl.Save()
				changed++
			}
		}

		if changed != 0 {
			fmt.Printf("[*] changed \033[96m%d\033[0m localized names\n", changed)
		}
	} else {
		fmt.Printf("[?] name was already \"%s\"\n", name)
	}
}

func (p *Plist) ChangeVersion(version string) {
	if p.Change(version, "CFBundleVersion", "CFBundleShortVersionString") {
		fmt.Printf("[*] changed version to \"%s\"\n", version)
	} else {
		fmt.Printf("[?] version was already \"%s\"\n", version)
	}
}

func (p *Plist) ChangeBundleID(bundleID string) {
	orig := p.Get("CFBundleIdentifier")
	if orig == nil {
		orig = ""
	}

	if p.Change(bundleID, "CFBundleIdentifier") {
		fmt.Printf("[*] changed bundle id to \"%s\"\n", bundleID)
		changed := 0

		exts, _ := filepath.Glob(filepath.Join(p.AppPath, "*", "*.appex"))
		for _, ext := range exts {
			plPath := filepath.Join(ext, "Info.plist")
			if pl, err := NewPlist(plPath, "", false); err == nil && pl.Success {
				current := pl.Get("CFBundleIdentifier")
				if currentStr, ok := current.(string); ok {
					newID := strings.Replace(currentStr, orig.(string), bundleID, -1)
					pl.Set("CFBundleIdentifier", newID)
					pl.Save()
					changed++
				}
			}
		}

		if changed != 0 {
			fmt.Printf("[*] changed \033[96m%d\033[0m other bundle ids\n", changed)
		}
	} else {
		fmt.Printf("[?] bundle id was already \"%s\"\n", bundleID)
	}
}

func (p *Plist) ChangeMinimumVersion(minimum string) {
	if p.Change(minimum, "MinimumOSVersion") {
		fmt.Printf("[*] changed minimum version to \"%s\"\n", minimum)
	} else {
		fmt.Printf("[?] minimum version was already \"%s\"\n", minimum)
	}
}

func (p *Plist) MergePlist(path string) {
	pl, err := NewPlist(path, "", false)
	if err != nil || !pl.Success {
		fmt.Printf("[!] couldn't parse %s\n", path)
		return
	}

	changed := false
	keys := []string{}
	for k, v := range pl.Data {
		if p.Change(v, k) {
			changed = true
			keys = append(keys, k)
		}
	}

	if !changed {
		fmt.Println("[?] no modified plist entries")
	} else {
		fmt.Printf("[*] set plist keys: %s\n", strings.Join(keys, ", "))
	}
}
