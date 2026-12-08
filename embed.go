// Package atlantisui holds the files atlui carries with it: the agent
// skill (skill/SKILL.md), and the docs and examples it points to.
package atlantisui

import "embed"

//go:embed skill/SKILL.md README.md GUIDE.md examples/*.lua
var Files embed.FS
