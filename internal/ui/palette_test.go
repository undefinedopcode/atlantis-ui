package ui

import (
	"image/color"
	"testing"
)

func TestParseColor(t *testing.T) {
	for s, want := range map[string]color.RGBA{
		"rgb:ffff/0000/8080": {255, 0, 128, 255},
		"rgb:f/0/8":          {255, 0, 136, 255},
		"rgb:cc/66/66":       {0xcc, 0x66, 0x66, 255},
		"#1e1e2e":            {0x1e, 0x1e, 0x2e, 255},
	} {
		if got, ok := ParseColor(s); !ok || got != want {
			t.Errorf("%s: %v %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "rgb:", "rgb:1/2", "rgb:zz/00/00", "rgb:12345/0/0", "red"} {
		if _, ok := ParseColor(s); ok {
			t.Errorf("%q parsed", s)
		}
	}
}

func TestThemeFrom(t *testing.T) {
	var p Palette
	for _, body := range []string{"11;rgb:fafa/fafa/fafa", "10;rgb:2020/2020/2020",
		"4;4;rgb:00/00/ff", "4;12;rgb:aa/aa/ff", "4;3;rgb:99/77/00", "4;99;rgb:00/00/00"} {
		p.Set(body)
	}
	if p.Set("52;c;abc") || p.Set("4;x;rgb:0/0/0") {
		t.Fatal("not colours, yet set")
	}
	if p.Set("11;rgb:fa/fa/fa") || !p.Set("11;rgb:ff/ff/ff") || !p.Set("11;rgb:fafa/fafa/fafa") {
		t.Fatal("only a change is news")
	}
	th := ThemeFrom(DefaultTheme(), p)
	if th.BG != rgb(0xfafafa) || th.FG != rgb(0x202020) {
		t.Fatalf("bg %v fg %v", th.BG, th.FG)
	}
	if luminance(th.Panel) > luminance(th.BG) || luminance(th.Dim) < luminance(th.FG) {
		t.Fatal("the neutrals aren't between background and foreground")
	}
	// On white, the dark blue stands out more than the pale one.
	if th.Accent != rgb(0x0000ff) || th.Focus != th.Accent || th.Warning != rgb(0x997700) {
		t.Fatalf("accent %v warning %v", th.Accent, th.Warning)
	}
	// Only the palette known (as atlantis answers): the neutrals stay.
	var q Palette
	q.Set("4;4;rgb:81/a2/be")
	th = ThemeFrom(DefaultTheme(), q)
	if th.BG != DefaultTheme().BG || th.Accent != rgb(0x81a2be) {
		t.Fatalf("%v %v", th.BG, th.Accent)
	}
}
