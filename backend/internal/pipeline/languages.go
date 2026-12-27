package pipeline

import (
	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/parser/rpgle"
)

// languages returns all languages of source files. To add a parser, register it
// here.
func languages() []parser.Registration {
	return []parser.Registration{
		{Language: model.LanguageRPGLE, Extensions: []string{".rpgle", ".sqlrpgle", ".rpgleinc"}, Parse: rpgle.Parse},
		{Language: model.LanguageRPG, Extensions: []string{".rpg"}},
		{Language: model.LanguageCOBOL, Extensions: []string{".cbl", ".cob", ".cblle", ".sqlcblle"}},
		{Language: model.LanguageCL, Extensions: []string{".clp", ".clle"}},
		{Language: model.LanguageDDS, Extensions: []string{".pf", ".lf", ".dspf", ".prtf"}},
		{Language: model.LanguageSQL, Extensions: []string{".sql"}},
	}
}
