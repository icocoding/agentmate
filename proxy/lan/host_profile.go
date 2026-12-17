package lan

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/icocoding/agentmate/proxy/localstate"
)

const hostProfileFile = "lan-host-profile.json"

type hostProfile struct {
	Name   string `json:"name"`
	Remark string `json:"remark"`
}

var invalidHostProfile = errors.New("请检查主机名称和备注。")

func cleanHostProfile(name, remark string) (hostProfile, error) {
	profile := hostProfile{Name: strings.TrimSpace(name), Remark: strings.TrimSpace(remark)}
	valid := func(value string, max int) bool {
		return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && !strings.ContainsFunc(value, unicode.IsControl)
	}
	if !valid(profile.Name, 100) || !valid(profile.Remark, 160) {
		return hostProfile{}, invalidHostProfile
	}
	return profile, nil
}

func loadHostProfile(state *localstate.Dir) (hostProfile, error) {
	raw, err := localstate.Read(filepath.Join(state.Path, hostProfileFile), 4096)
	if errors.Is(err, os.ErrNotExist) {
		return hostProfile{}, nil
	}
	if err != nil {
		return hostProfile{}, err
	}
	var value hostProfile
	if err := json.Unmarshal(raw, &value); err != nil {
		return hostProfile{}, err
	}
	return cleanHostProfile(value.Name, value.Remark)
}

// The caller holds s.mu while reading or updating the published host identity.
func (s *lanService) hostName() string {
	if s.profile.Name != "" {
		return s.profile.Name
	}
	return s.label
}

func (s *lanService) hostDisplay() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := s.hostName()
	if s.profile.Remark != "" {
		return name + " · " + s.profile.Remark
	}
	return name
}

func (s *lanService) saveHostProfile(name, remark string) error {
	value, err := cleanHostProfile(name, remark)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.state.Save(hostProfileFile, value); err != nil {
		return err
	}
	s.profile = value
	return nil
}
