package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// Icon SVGs from Kubai Icons (https://icons.kubai.design), MIT licensed,
// and Lucide (https://lucide.dev), ISC licensed, with currentColor strokes
// so they follow the text and theme colors.
//
//go:embed assets/kubai/*.svg assets/icons/*.svg
var iconFS embed.FS

var (
	icBack       = mustIcon("arrow-left.svg")
	icPlus       = mustIcon("plus.svg")
	icCards      = mustIcon("cards.svg")
	icCopy       = mustIcon("copy.svg")
	icPencil     = mustIcon("pencil.svg")
	icX          = mustIcon("x.svg")
	icSave       = mustIcon("save.svg")
	icWand       = mustIcon("wand.svg")
	icTrash      = mustIcon("trash.svg")
	icFolder     = mustIcon("folder.svg")
	icFolderOpen = mustIcon("folder-open.svg")
	icUpdate     = mustIconAt("assets/icons/arrow-up.svg")
)

func mustIcon(name string) *ui.SVG {
	return mustIconAt("assets/kubai/" + name)
}

func mustIconAt(path string) *ui.SVG {
	b, err := iconFS.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(b)
}
