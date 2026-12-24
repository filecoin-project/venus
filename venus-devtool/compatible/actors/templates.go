package main

import (
	"bytes"
	"fmt"
	"go/build"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/filecoin-project/venus/venus-devtool/util"
)

const (
	goSourceCodeExt = ".go"

	goTemplateExt    = ".go.template"
	goTemplateExtLen = len(goTemplateExt)

	separatedGoTemplateExt    = ".sep.go.template"
	separatedGoTemplateExtLen = len(separatedGoTemplateExt)
)

var separatedSuffixes = []string{
	"state.go.template",
	"message.go.template",
}

var replacers = [][2]string{
	{
		"\"github.com/filecoin-project/lotus/chain/types\"",
		"\"github.com/filecoin-project/venus/venus-shared/actors/types\"",
	},
	{
		"github.com/filecoin-project/lotus/chain/actors",
		"github.com/filecoin-project/venus/venus-shared/actors",
	},
	{
		"\"github.com/filecoin-project/lotus/node/modules/dtypes\"",
		"",
	},
	{
		"dtypes.NetworkName",
		"string",
	},
	{"\"golang.org/x/xerrors\"", "\"fmt\""},
	{"xerrors.Errorf", "fmt.Errorf"},
	// fixed: actors/builtin/miner/state.v9.go:61:10: fmt.Errorf format %w has arg r of wrong type interface{}
	{"failed to get available balance: %w", "failed to get available balance: %v"},
	// FIP-0121 removes the verifreg and datacap actors in version 20, so skip them there.
	{
		`            verifreg{{.}} "github.com/filecoin-project/go-state-types/builtin/v{{.}}/verifreg"`,
		`            {{if (lt . 20)}}verifreg{{.}} "github.com/filecoin-project/go-state-types/builtin/v{{.}}/verifreg"{{end}}`,
	},
	{
		`            datacap{{.}} "github.com/filecoin-project/go-state-types/builtin/v{{.}}/datacap"`,
		`            {{if (lt . 20)}}datacap{{.}} "github.com/filecoin-project/go-state-types/builtin/v{{.}}/datacap"{{end}}`,
	},
	{
		`                        case manifest.VerifregKey:
                            registry = append(registry, RegistryEntry{
                                code: codeID,
                                methods: verifreg{{.}}.Methods,
                                state:   new(verifreg{{.}}.State),
                            })
                        {{if (ge . 9)}}case manifest.DatacapKey:
                            registry = append(registry, RegistryEntry{
                                code:    codeID,
                                methods: datacap{{.}}.Methods,
                                state:   new(datacap{{.}}.State),
                            }){{end}}`,
		`                        {{if (lt . 20)}}case manifest.VerifregKey:
                            registry = append(registry, RegistryEntry{
                                code: codeID,
                                methods: verifreg{{.}}.Methods,
                                state:   new(verifreg{{.}}.State),
                            })
                        {{if (ge . 9)}}case manifest.DatacapKey:
                            registry = append(registry, RegistryEntry{
                                code:    codeID,
                                methods: datacap{{.}}.Methods,
                                state:   new(datacap{{.}}.State),
                            }){{end}}{{end}}`,
	},
	{
		"\t\tverifreg{{.}}.MinVerifiedDealSize = size",
		"\t\t{{if (lt . 20)}}verifreg{{.}}.MinVerifiedDealSize = size{{end}}",
	},
	// Version 20 drops the power ramp fields, the reward ramp arguments and the system actor manifest cid.
	{
		`{{if (ge .v 15)}}s.State.RampStartEpoch{{else}}0{{end}}`,
		`{{if (and (ge .v 15) (lt .v 20))}}s.State.RampStartEpoch{{else}}0{{end}}`,
	},
	{
		`{{if (ge .v 15)}}s.State.RampDurationEpochs{{else}}0{{end}}`,
		`{{if (and (ge .v 15) (lt .v 20))}}s.State.RampDurationEpochs{{else}}0{{end}}`,
	},
	{
		`{{if (ge .v 15)}}return miner{{.v}}.InitialPledgeForPower(`,
		`{{if (and (ge .v 15) (lt .v 20))}}return miner{{.v}}.InitialPledgeForPower(`,
	},
	{
		`{{if (ge .v 8)}}BuiltinActors: builtinActors,{{end}}`,
		`{{if (and (ge .v 8) (lt .v 20))}}BuiltinActors: builtinActors,{{end}}`,
	},
	{
		`{{if (ge . 8)}}, builtinActors{{end}}`,
		`{{if (and (ge . 8) (lt . 20))}}, builtinActors{{end}}`,
	},
	{
		`{{if (ge .v 8)}}, builtinActors cid.Cid{{end}}`,
		`{{if (and (ge .v 8) (lt .v 20))}}, builtinActors cid.Cid{{end}}`,
	},
	{
		"{{if (le .v 7)}}\n\treturn cid.Undef",
		"{{if (or (le .v 7) (ge .v 20))}}\n\treturn cid.Undef",
	},
	{
		"{{if (le .v 7)}}\n\treturn xerrors.New(\"cannot set manifest cid before v8\")\n{{else}}",
		"{{if (le .v 7)}}\n\treturn xerrors.New(\"cannot set manifest cid before v8\")\n{{else if (ge .v 20)}}\n\treturn xerrors.New(\"system actor state has no manifest cid from v20\")\n{{else}}",
	},
	// FIP-0122 gives the continued-fault penalty a weight; passing the weight denominator
	// keeps the pre-v20 full penalty until the sector weight is wired in.
	{
		"\t\tsmoothing{{.}} \"github.com/filecoin-project/go-state-types/builtin/v{{.}}/util/smoothing\"",
		"\t\tsmoothing{{.}} \"github.com/filecoin-project/go-state-types/builtin/v{{.}}/util/smoothing\"\n\t\t{{- if (ge . 20)}}\n\t\treward{{.}} \"github.com/filecoin-project/go-state-types/builtin/v{{.}}/reward\"\n\t\t{{- end -}}",
	},
	{
		"                qaSectorPower,\n            ), nil\n        {{- end}}",
		"                qaSectorPower,\n                {{if (ge . 20)}}reward{{.}}.Denom,{{end}}\n            ), nil\n        {{- end}}",
	},
	// FIP-0119 doubles the sector max lifetime from nv30; the pinned lotus template predates the Version30 branch.
	{
		"func GetSectorMaxLifetime(proof abi.RegisteredSealProof, nwVer network.Version) abi.ChainEpoch {\n\tif nwVer <= network.Version10 {\n\t\treturn builtin4.SealProofPoliciesV0[proof].SectorMaxLifetime\n\t}\n\n\treturn builtin.SealProofPoliciesV11[proof].SectorMaxLifetime\n}",
		"func GetSectorMaxLifetime(proof abi.RegisteredSealProof, nwVer network.Version) abi.ChainEpoch {\n\tswitch {\n\tcase nwVer <= network.Version10:\n\t\treturn builtin4.SealProofPoliciesV0[proof].SectorMaxLifetime\n\tcase nwVer < network.Version30:\n\t\treturn builtin.SealProofPoliciesV11[proof].SectorMaxLifetime\n\tdefault:\n\t\treturn builtin.SealProofPoliciesV30[proof].SectorMaxLifetime\n\t}\n}",
	},
	// The nv30 state tree decodes actor state by actors version rather than by
	// code CID, so the init actor needs a version-keyed loader in addition to Load.
	{
		"func MakeState(store adt.Store, av actorstypes.Version, networkName string) (State, error) {",
		`// LoadByVersion opens init state using the actors version of a Wasm bundle.
func LoadByVersion(store adt.Store, av actorstypes.Version, head cid.Cid) (State, error) {
	switch av {
{{range .versions}}
    {{if (ge . 8)}}
	case actorstypes.Version{{.}}:
		return load{{.}}(store, head)
    {{end}}
{{end}}
	}
	return nil, fmt.Errorf("unknown init actor version %d", av)
}

func MakeState(store adt.Store, av actorstypes.Version, networkName string) (State, error) {`,
	},
}

func findActorsPkgDir() (string, error) {
	pkg, err := build.Import("github.com/filecoin-project/lotus/chain/actors", ".", build.FindOnly)
	if err != nil {
		return "", fmt.Errorf("find local build path for louts: %w", err)
	}

	return pkg.Dir, nil
}

func fetch(src, dst string, paths []string) error {
	err := os.MkdirAll(dst, 0o755)
	if err != nil {
		return fmt.Errorf("mkdir-all for %s: %w", dst, err)
	}

	for _, rel := range paths {
		if err := fetchOne(src, dst, rel, replacers); err != nil {
			return fmt.Errorf("fetch template for %s: %w", rel, err)
		}

		log.Printf("\t%s done", rel)
	}

	return nil
}

func filterSamePkg(data []byte) []byte {
	lines := bytes.Split(data, []byte("\n"))
	lineLen := len(lines)
	buf := &bytes.Buffer{}
	pkgs := make(map[string]struct{})
	var start, end bool
	for i, line := range lines {
		str := strings.TrimSpace(string(line))
		if str == "import (" {
			start = true
		}
		if start && str == ")" {
			end = true
			start = false
		}
		if start && !end {
			pkg := strings.TrimSpace(string(line))
			if _, ok := pkgs[pkg]; ok && strings.HasPrefix(pkg, "\"") {
				continue
			} else {
				pkgs[pkg] = struct{}{}
			}
		}
		buf.Write(line)
		if i == lineLen-1 && len(line) == 0 {
		} else {
			buf.WriteString("\n")
		}
	}

	return buf.Bytes()
}

func fetchOne(srcDir, dstDir string, rel string, replacers [][2]string) error {
	dstRel := rel
	for _, suffix := range separatedSuffixes {
		if strings.HasSuffix(rel, suffix) {
			dstRel = strings.ReplaceAll(rel, goTemplateExt, separatedGoTemplateExt)
			break
		}
	}

	fsrc, err := os.Open(filepath.Join(srcDir, rel))
	if err != nil {
		return fmt.Errorf("open source file: %w", err)
	}

	defer fsrc.Close() // nolint: errcheck

	dstPath := filepath.Join(dstDir, dstRel)
	err = os.MkdirAll(filepath.Dir(dstPath), 0o755)
	if err != nil {
		return fmt.Errorf("mkdir for %s: %w", dstPath, err)
	}

	fdst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open dst file: %w", err)
	}

	defer fdst.Close() // nolint: errcheck

	var buf bytes.Buffer

	if _, err := buf.WriteString(fmt.Sprintf("// FETCHED FROM LOTUS: %s\n\n", rel)); err != nil {
		return fmt.Errorf("write file header: %w", err)
	}

	_, err = io.Copy(&buf, fsrc)
	if err != nil {
		return fmt.Errorf("copy to buffer: %w", err)
	}

	data := buf.Bytes()
	for _, replacer := range replacers {
		data = bytes.ReplaceAll(data, []byte(replacer[0]), []byte(replacer[1]))
	}

	data = filterSamePkg(data)

	if !strings.HasSuffix(dstPath, ".template") && !strings.HasSuffix(dstPath, ".md") {
		data, err = util.FmtFile("", data)
		if err != nil {
			return err
		}
	}

	_, err = io.Copy(fdst, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("copy to dst file: %w", err)
	}

	err = fdst.Sync()
	if err != nil {
		return fmt.Errorf("dst file sync: %w", err)
	}

	return nil
}
