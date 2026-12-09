// Package buildinfo resolve a versão e a hora do build gravadas no binário.
package buildinfo

import (
	"runtime/debug"
	"strings"
	"time"
)

// Info reúne os metadados de build exibidos no rodapé da área logada.
type Info struct {
	Version string
	Time    time.Time
}

// Version e BuildTime são preenchidos no link, por exemplo:
//
//	go build -ldflags "-X app/pkg/buildinfo.Version=2edb78b4 \
//	  -X app/pkg/buildinfo.BuildTime=2026-12-09T12:00:00Z"
//
// O pipeline de CD deve sobrescrevê-los (ver AGENTS.md).
var (
	Version   string
	BuildTime string
)

// Resolve devolve a versão curta e a hora do build. Valores injetados por
// ldflags têm prioridade; o que faltar cai para a metadata VCS que o Go embute
// nos builds feitos no host (no Docker não há .git no contexto).
func Resolve() Info {
	info, _ := debug.ReadBuildInfo()

	return resolve(Version, BuildTime, info)
}

// resolve é o núcleo puro, sem dependência do binário em execução, para que os
// testes controlem a metadata de entrada.
func resolve(version, buildTime string, info *debug.BuildInfo) Info {
	result := Info{
		Version: strings.TrimSpace(version),
		Time:    parseBuildTime(buildTime),
	}

	if result.Version == "" || result.Time.IsZero() {
		revision, vcsTime := vcsSettings(info)

		if result.Version == "" {
			result.Version = shortRevision(revision)
		}

		if result.Time.IsZero() {
			result.Time = parseBuildTime(vcsTime)
		}
	}

	return result
}

// vcsSettings extrai a revisão e a hora que o Go embute no build.
func vcsSettings(info *debug.BuildInfo) (string, string) {
	if info == nil {
		return "", ""
	}

	var revision, vcsTime string

	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.time":
			vcsTime = setting.Value
		}
	}

	return revision, vcsTime
}

// parseBuildTime aceita RFC3339 (com ou sem offset) e normaliza para UTC.
// Valores vazios ou inválidos devolvem o zero de time.Time.
func parseBuildTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}

	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}
	}

	return parsed.UTC()
}

// shortRevision trunca a revisão VCS completa em 8 caracteres. O valor vindo
// de ldflags não passa por aqui: o contrato já é o SHA curto.
func shortRevision(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > 8 {
		return raw[:8]
	}

	return raw
}
