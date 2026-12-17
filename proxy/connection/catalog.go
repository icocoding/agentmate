package connection

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/icocoding/agentmate/proxy/localstate"
)

const ProfilesFile = "lan-cli-connections.json"

func ReadProfiles(state *localstate.Dir) (map[string]Profile, []byte, error) {
	profiles := map[string]Profile{}
	if state == nil {
		return profiles, nil, nil
	}
	data, err := localstate.Read(filepath.Join(state.Path, ProfilesFile), 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return profiles, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if json.Unmarshal(data, &profiles) != nil || profiles == nil {
		return nil, nil, errors.New("invalid CLI catalog")
	}
	return profiles, data, nil
}
