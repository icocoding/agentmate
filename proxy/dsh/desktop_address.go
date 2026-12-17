package dsh

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/icocoding/agentmate/proxy/localstate"
	"gopkg.in/yaml.v3"
)

func ConfigureDesktopAddress(home, port string) error {
	if !filepath.IsAbs(home) {
		return errors.New("invalid DSH home")
	}
	origin, err := RemoteOrigin("http://127.0.0.1:" + port)
	if err != nil || origin.Port() != port {
		return errors.New("invalid DSH Desktop listener port")
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	lock, err := localstate.Open(filepath.Join(home, "agma-session-links"))
	if err != nil {
		return err
	}
	defer lock.Close()

	patchPath := filepath.Join(home, "profiles", "desktop", "cordis.patch.yml")
	before, err := localstate.Read(patchPath, 1<<20)
	if err != nil {
		return err
	}
	updated, err := DesktopAddressPatch(before, port)
	if err != nil || updated == nil {
		return err
	}
	if err := BackupDesktopPatch(lock.Path, "desktop-profile.before-agma-address.yml", before); err != nil {
		return err
	}
	return WriteDesktopLinkFile(patchPath, updated, before)
}

type desktopProfilePatch struct {
	ID     string                `yaml:"id"`
	Insert []desktopProfilePatch `yaml:"insert"`
	Config yaml.Node             `yaml:"config"`
}

func DesktopAddressPatch(before []byte, port string) ([]byte, error) {
	var rows []desktopProfilePatch
	reader := yaml.NewDecoder(bytes.NewReader(before))
	if err := reader.Decode(&rows); err != nil && err != io.EOF {
		return nil, errors.New("could not read the DSH Desktop profile patch")
	}
	if reader.Decode(new(yaml.Node)) != io.EOF {
		return nil, errors.New("expected a single DSH Desktop profile patch")
	}
	for _, row := range rows {
		if row.ID == "webserver" {
			var config struct {
				Host string `yaml:"host"`
				Port string `yaml:"port"`
			}
			if row.Config.Decode(&config) == nil && config.Host == "127.0.0.1" && config.Port == port {
				return nil, nil
			}
			return nil, errors.New("DSH Desktop already has a different webserver override")
		}
		for _, added := range row.Insert {
			if added.ID == "webserver" {
				return nil, errors.New("DSH Desktop already defines a custom webserver")
			}
		}
	}
	// DSH replaces the row's config, so retain the shipped listener settings
	// and pin just the origin to which the existing credential is bound.
	const entry = `
# Agma DSH Desktop pairing address
- id: webserver
  config:
    host: '127.0.0.1'
    port: %s
    tls: !!js ctx.webStartup.tls
    compression: gzip
    compressionLevel: 1
    compressionThresholdBytes: 1024
`
	offset := len(before)
	if end := bytes.TrimRight(before, " \t\r\n"); bytes.HasSuffix(end, []byte("\n...")) {
		offset = len(end) - 4
	}
	result := append(append([]byte(nil), before[:offset]...), fmt.Sprintf(entry, port)...)
	return append(result, before[offset:]...), nil
}
