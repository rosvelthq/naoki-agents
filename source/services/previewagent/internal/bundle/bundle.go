// Package bundle compiles the preview agent (web/src/agent.ts) into the single
// minified script the proxy serves. It is the one definition of the build:
// internal/build writes its output to dist/agent.min.js, and the freshness test
// in the root package rebuilds it in memory and compares, so neither CI nor a
// developer needs Node.
package bundle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// Entry and Output are relative to the module root.
const (
	Entry    = "web/src/agent.ts"
	Protocol = "web/src/protocol.ts"
	Output   = "dist/agent.min.js"
)

var protocolVersionDecl = regexp.MustCompile(`(?m)^export const PROTOCOL_VERSION = (\d+);`)

// Build bundles and minifies the agent found under moduleRoot and returns the
// script, header first. The output depends only on the sources and the pinned
// esbuild version, never on the machine or the checkout path.
func Build(moduleRoot string) ([]byte, error) {
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		return nil, err
	}
	version, err := protocolVersion(filepath.Join(root, filepath.FromSlash(Protocol)))
	if err != nil {
		return nil, err
	}
	res := api.Build(api.BuildOptions{
		AbsWorkingDir:     root,
		EntryPoints:       []string{filepath.FromSlash(Entry)},
		Bundle:            true,
		Write:             false,
		Format:            api.FormatIIFE,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2018,
		Charset:           api.CharsetASCII,
		LegalComments:     api.LegalCommentsNone,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		TreeShaking:       api.TreeShakingTrue,
		Banner:            map[string]string{"js": header(version)},
		LogLevel:          api.LogLevelSilent,
	})
	if len(res.Errors) > 0 {
		msgs := api.FormatMessages(res.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return nil, fmt.Errorf("bundle %s:\n%s", Entry, strings.Join(msgs, ""))
	}
	if len(res.OutputFiles) != 1 {
		return nil, fmt.Errorf("bundle %s: want 1 output file, got %d", Entry, len(res.OutputFiles))
	}
	return res.OutputFiles[0].Contents, nil
}

func header(version string) string {
	return "/* Naoki preview agent, protocol v" + version +
		". Generated from " + Entry + " by internal/build (go generate) - do not edit. */"
}

// protocolVersion reads PROTOCOL_VERSION from protocol.ts, the single source
// of the version, so the header cannot drift from what the agent speaks.
func protocolVersion(path string) (string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	m := protocolVersionDecl.FindAllSubmatch(src, -1)
	if len(m) != 1 {
		return "", errors.New(Protocol + ": want exactly one `export const PROTOCOL_VERSION = <int>;`")
	}
	return string(m[0][1]), nil
}
