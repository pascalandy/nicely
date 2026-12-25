package taskwarrior

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestCallerRefusals needs no answer of task beyond the healthy one.
func TestCallerRefusals(t *testing.T) {
	tool(t, "")
	milk := []string{"milk"}
	for name, tc := range map[string]struct {
		example
		files map[string]string
		code  contract.Code
	}{
		"override":          {example{path: "export", args: []string{"rc.hooks=1"}}, nil, invalid},
		"other config":      {example{path: "count", args: []string{"rc:/x"}}, nil, invalid},
		"end of options":    {example{path: "ids", args: []string{"--"}}, nil, invalid},
		"empty word":        {example{path: "export", args: []string{" "}}, nil, invalid},
		"unknown attribute": {example{path: "done", args: []string{"nosuch:1"}}, nil, invalid},
		"unknown values":    {example{path: "values", args: []string{"nosuch"}}, nil, invalid},
		"bad report":        {example{path: "report", args: []string{"a b"}}, nil, invalid},
		"bad limit":         {example{path: "export", opts: flags{"limit": "0"}}, nil, invalid},
		"bad reference":     {example{path: "get", args: []string{"--x"}}, nil, invalid},
		"secret reference":  {example{path: "get", args: []string{"rc.sync.encryption_secret"}}, nil, invalid},
		"bad expression":    {example{path: "calculate", args: []string{"rc.hooks=1"}}, nil, invalid},
		"two tasks":         {example{path: "info", args: milk}, nil, invalid},
		"bad period":        {example{path: "calendar", args: []string{"rc.x=1"}}, nil, invalid},
		"bad color":         {example{path: "colors", opts: flags{"sample": "rc.x=1"}}, nil, invalid},
		"empty task":        {example{path: "add", args: []string{""}}, nil, invalid},
		"bad run ID":        {example{path: "add", args: milk, opts: flags{"run-id": "A B"}}, nil, invalid},
		"bad tag":           {example{path: "add", args: milk, lists: map[string][]string{"tag": {"a b"}}}, nil, invalid},
		"bad set":           {example{path: "add", args: milk, lists: map[string][]string{"set": {"nosuch=1"}}}, nil, invalid},
		"no change":         {example{path: "modify", args: milk}, nil, invalid},
		"empty text":        {example{path: "append", args: milk, opts: flags{"text": ""}}, nil, invalid},
		"empty description": {example{path: "modify", args: milk, opts: flags{"description": ""}}, nil, invalid},
		"bad setting":       {example{path: "config set", args: []string{"-x", "1"}}, nil, invalid},
		"secret setting":    {example{path: "config set", args: []string{"sync.encryption_secret", "x"}}, nil, invalid},
		"comment as value":  {example{path: "config set", args: []string{"x", "a#b"}}, nil, invalid},
		"reserved context":  {example{path: "context define", args: []string{"list", "+x"}}, nil, invalid},
		"no shared folder":  {example{path: "sync", opts: flags{"folder": "$D/none"}}, nil, invalid},
		"no task":           {example{path: "done", args: milk}, map[string]string{"data/taskchampion.sqlite3": ""}, client.CodeNoMatch},
		"no setting":        {example{path: "config unset", args: []string{"none"}}, nil, client.CodeNoMatch},
		"no context":        {example{path: "context use", args: []string{"nope"}}, nil, client.CodeNoMatch},
		"no config":         {example{path: "count", opts: flags{"taskrc": "$D/none"}}, nil, client.CodeFileNotFound},
		"no input":          {example{path: "import", args: []string{"$D/none"}}, nil, client.CodeFileNotFound},
		"no database":       {example{path: "count", opts: flags{"data": "$D/shared"}}, nil, client.CodeDataNotFound},
		"no old files":      {example{path: "import-v2", opts: flags{"data": "$D/shared"}}, nil, client.CodeFileNotFound},
		"cut JSON":          {example{path: "import", args: []string{"$D/t.json"}}, map[string]string{"t.json": `[{"description":"a"`}, client.CodeImportInvalid},
		"no description":    {example{path: "import", args: []string{"$D/t.json"}}, map[string]string{"t.json": `[{"project":"a"}]`}, client.CodeImportInvalid},
		"empty import":      {example{path: "import", args: []string{"$D/t.json"}}, map[string]string{"t.json": `[]`}, client.CodeImportInvalid},
		"delete asks":       {example{path: "delete", args: milk}, nil, contract.ConfirmationRequired},
		"purge asks":        {example{path: "purge", args: milk}, nil, contract.ConfirmationRequired},
		"denotate asks":     {example{path: "denotate", args: milk, opts: flags{"text": "x"}}, nil, contract.ConfirmationRequired},
		"undo asks":         {example{path: "undo"}, nil, contract.ConfirmationRequired},
		"bulk asks":         {example{path: "start", args: milk}, map[string]string{"data/taskchampion.sqlite3": one + two + strings.ReplaceAll(two, "2222", "4444")}, contract.ConfirmationRequired},
		"setting asks":      {example{path: "config set", args: []string{"extra", "2"}}, nil, contract.ConfirmationRequired},
		"unset asks":        {example{path: "config unset", args: []string{"extra"}}, nil, contract.ConfirmationRequired},
		"context asks":      {example{path: "context define", args: []string{"other", "+x"}}, nil, contract.ConfirmationRequired},
		"deletion asks":     {example{path: "context delete", args: []string{"other"}}, nil, contract.ConfirmationRequired},
		"purge of open":     {example{path: "purge", args: milk, opts: yes}, map[string]string{"data/taskchampion.sqlite3": one}, client.CodeStateConflict},
		"nothing to undo":   {example{path: "undo", opts: yes}, map[string]string{"data/undo.log": ""}, client.CodeNothingToUndo},
		"no sync":           {example{path: "sync"}, nil, client.CodeSyncNotConfigured},
		"no branch":         {example{path: "sync"}, map[string]string{"rc": "sync.git.local_path=/x\n"}, client.CodeSyncNotConfigured},
		"server":            {example{path: "sync"}, map[string]string{"rc": "sync.server.url=http://127.0.0.1:9\n"}, client.CodeSyncNeedsServer},
		"old server":        {example{path: "sync"}, map[string]string{"rc": "sync.server.origin=http://127.0.0.1:9\n"}, client.CodeSyncNeedsServer},
		"Google":            {example{path: "sync"}, map[string]string{"rc": "sync.gcp.bucket=b\n"}, client.CodeSyncNeedsServer},
		"Amazon":            {example{path: "sync"}, map[string]string{"rc": "sync.aws.bucket=b\n"}, client.CodeSyncNeedsServer},
		"git remote":        {example{path: "sync"}, map[string]string{"rc": "sync.git.local_path=/x\nsync.git.remote=origin\n"}, client.CodeSyncNeedsServer},
		"no git":            {example{path: "sync"}, map[string]string{"rc": "sync.git.local_path=/x\nsync.git.branch=b\nsync.encryption_secret=x\n"}, contract.PrereqMissing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := folder(t)
			for file, text := range tc.files {
				put(t, dir, file, text)
			}
			refuses(t, tc.call(t, dir), tc.code, dir)
		})
	}
}
