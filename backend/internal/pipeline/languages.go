package pipeline

import (
	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/parser/rpgle"
)

// newRegistry returns all languages of source files. To add a parser, register
// it here.
func newRegistry() (*parser.Registry, error) {
	return parser.NewRegistry(
		parser.Registration{Language: model.LanguageRPGLE, Extensions: []string{".rpgle", ".sqlrpgle", ".rpgleinc"}, Parse: rpgle.Parse},
		parser.Registration{Language: model.LanguageRPG, Extensions: []string{".rpg"}},
		parser.Registration{Language: model.LanguageCOBOL, Extensions: []string{".cbl", ".cob", ".cblle", ".sqlcblle"}},
		parser.Registration{Language: model.LanguageCL, Extensions: []string{".clp", ".clle"}},
		parser.Registration{Language: model.LanguageDDS, Extensions: []string{".pf", ".lf", ".dspf", ".prtf"}},
		parser.Registration{Language: model.LanguageSQL, Extensions: []string{".sql"}},
	)
}
