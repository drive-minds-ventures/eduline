package contractdoc

import (
	"embed"
	"path"
	"strings"
)

// The document templates we have as files: templates/<Bitrix24 template id>-<name>.docx (the files Cyberio uploaded;
// the contracts 53, 55, 61 and 63 are the 20 Dec 2026 texts). To change a wording, replace the file. The repository is
// public: never commit one with the company stamp or a signature in it. Their places hold blank pictures instead, which
// a new file needs too (seal.go; TestTemplatesSealIsBlank checks both).
//
//go:embed templates/*.docx
var templateFiles embed.FS

// TemplateFile is a template's .docx; ok is false when we have no file for that id.
func TemplateFile(id string) (docx []byte, ok bool, err error) {
	names, err := templateFiles.ReadDir("templates")
	if err != nil {
		return nil, false, err
	}
	for _, n := range names {
		if strings.HasPrefix(n.Name(), id+"-") {
			docx, err := templateFiles.ReadFile(path.Join("templates", n.Name()))
			return docx, err == nil, err
		}
	}
	return nil, false, nil
}

// Template is a template's paragraphs, from its file.
func Template(id string) (paras []Para, ok bool, err error) {
	docx, ok, err := TemplateFile(id)
	if err != nil || !ok {
		return nil, false, err
	}
	paras, err = Parse(docx)
	return paras, err == nil, err
}
