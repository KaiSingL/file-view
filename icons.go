package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// Icon SVGs from Kubai Icons (https://icons.kubai.design), MIT licensed,
// line style in currentColor so they follow the text and theme colors.
//
//go:embed assets/kubai/*.svg
var iconFS embed.FS

var (
	icBack       = mustIcon("arrow-left.svg")
	icPlus       = mustIcon("plus.svg")
	icSliders    = mustIcon("sliders.svg")
	icSparkles   = mustIcon("sparkles.svg")
	icCopy       = mustIcon("copy.svg")
	icPencil     = mustIcon("pencil.svg")
	icX          = mustIcon("x.svg")
	icSave       = mustIcon("save.svg")
	icTrash      = mustIcon("trash.svg")
	icFolder     = mustIcon("folder.svg")
	icFolderOpen = mustIcon("folder-open.svg")
	icList       = mustIcon("list.svg")
	icSettings   = mustIcon("settings.svg")
)

func mustIcon(name string) *ui.SVG {
	b, err := iconFS.ReadFile("assets/kubai/" + name)
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(b)
}
