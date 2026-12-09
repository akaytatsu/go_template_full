package web

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"sync"
)

const (
	// staticVersionLength é o número de caracteres hexadecimais do hash de
	// conteúdo dos assets. 16 caracteres (8 bytes) dão 64 bits de espaço para
	// chave de cache — colisão entre builds é desprezível.
	staticVersionLength = 16

	// staticHashDomain separa o hash dos assets de qualquer outro uso do
	// SHA-256 e permite rotacionar todas as URLs mudando a versão do algoritmo.
	staticHashDomain = "app/static-v1\x00"

	staticPrefix = "/static/"
)

var (
	staticVersionOnce  sync.Once
	staticVersionValue string
	staticVersionErr   error
)

// StaticVersion devolve o hash determinístico do conjunto de arquivos embutidos
// em static/. Como o //go:embed é resolvido no build, o hash é o mesmo em
// qualquer réplica do mesmo commit e muda quando qualquer asset muda — é o que
// permite servir /static/{hash}/<arquivo> com cache imutável sem passo de build
// nem variável de CI.
//
// O valor é calculado uma vez por processo. O erro só seria possível se o
// embed estivesse corrompido; ele fica cacheado junto com o valor.
func StaticVersion() (string, error) {
	staticVersionOnce.Do(func() {
		staticFS, err := StaticFS()
		if err != nil {
			staticVersionErr = fmt.Errorf("erro ao abrir os assets embutidos: %w", err)
			return
		}

		staticVersionValue, staticVersionErr = computeStaticVersion(staticFS)
	})

	return staticVersionValue, staticVersionErr
}

// computeStaticVersion percorre fsys em ordem lexical (garantida pelo
// fs.WalkDir) e combina, para cada arquivo regular, o caminho prefixado pelo
// tamanho e o SHA-256 do conteúdo. O prefixo de tamanho remove a ambiguidade de
// concatenar caminho e conteúdo (o conteúdo pode conter qualquer byte).
func computeStaticVersion(fsys fs.FS) (string, error) {
	digest := sha256.New()

	if _, err := io.WriteString(digest, staticHashDomain); err != nil {
		return "", fmt.Errorf("erro ao inicializar o hash dos assets: %w", err)
	}

	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		// Diretórios e entradas especiais não entram no hash: o que importa é
		// o conjunto de bytes servível.
		if !entry.Type().IsRegular() {
			return nil
		}

		return hashStaticFile(digest, fsys, name)
	})
	if err != nil {
		return "", fmt.Errorf("erro ao percorrer os assets estáticos: %w", err)
	}

	sum := digest.Sum(nil)

	return hex.EncodeToString(sum[:staticVersionLength/2]), nil
}

// hashStaticFile grava no digest o caminho prefixado pelo tamanho e o digest do
// conteúdo. O arquivo é sempre fechado; copy e close são combinados para que
// nenhum erro passe despercebido.
func hashStaticFile(digest io.Writer, fsys fs.FS, name string) error {
	file, err := fsys.Open(name)
	if err != nil {
		return fmt.Errorf("erro ao abrir %q: %w", name, err)
	}

	contentDigest := sha256.New()

	_, copyErr := io.Copy(contentDigest, file)
	closeErr := file.Close()

	if err := errors.Join(copyErr, closeErr); err != nil {
		return fmt.Errorf("erro ao ler %q: %w", name, err)
	}

	if _, err := io.WriteString(digest, strconv.Itoa(len(name))+":"+name); err != nil {
		return fmt.Errorf("erro ao escrever o caminho de %q no hash: %w", name, err)
	}

	if _, err := digest.Write(contentDigest.Sum(nil)); err != nil {
		return fmt.Errorf("erro ao escrever o digest de %q: %w", name, err)
	}

	return nil
}

// assetFunc devolve a função de template `asset`, que monta a URL versionada de
// um arquivo embutido. Nomes inválidos viram "#": o argumento é sempre literal
// de template, mas a validação impede que um caminho estranho chegue ao href.
func assetFunc(version string) func(string) string {
	return func(name string) string {
		name = strings.TrimPrefix(name, "/")

		if name == "." || !fs.ValidPath(name) {
			return "#"
		}

		return staticPrefix + version + "/" + name
	}
}
