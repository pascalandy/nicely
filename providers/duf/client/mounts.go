package client

import (
	"encoding/json"
)

// Mount is one mounted device, with the exact numbers of duf -json.
type Mount struct {
	Device     string `json:"device"`
	Group      string `json:"device_type"`
	MountPoint string `json:"mount_point"`
	Type       string `json:"fs_type"`
	Options    string `json:"opts"`
	Total      uint64 `json:"total"`
	Free       uint64 `json:"free"`
	Used       uint64 `json:"used"`
	Inodes     uint64 `json:"inodes"`
	InodesFree uint64 `json:"inodes_free"`
	InodesUsed uint64 `json:"inodes_used"`
	Blocks     uint64 `json:"blocks"`
	BlockSize  uint64 `json:"block_size"`
}

// decode reads duf -json, and refuses an entry that lacks a field.
func decode(stdout []byte) ([]Mount, error) {
	var raw []map[string]json.RawMessage
	mounts := []Mount{}
	if json.Unmarshal(stdout, &raw) != nil || raw == nil || json.Unmarshal(stdout, &mounts) != nil {
		return nil, runtimeError()
	}
	for _, entry := range raw {
		for _, name := range []string{
			"device", "device_type", "mount_point", "fs_type", "opts", "total", "free", "used",
			"inodes", "inodes_free", "inodes_used", "blocks", "block_size",
		} {
			if value, found := entry[name]; !found || string(value) == "null" {
				return nil, runtimeError()
			}
		}
	}
	return mounts, nil
}
