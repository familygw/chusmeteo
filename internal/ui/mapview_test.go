package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestPixelMapZoom(t *testing.T) {
	for _, v := range []View{viewMap, viewRadar} {
		for _, size := range [][2]int{{72, 24}, {110, 44}} {
			m := fakeModel(size[0], size[1], Options{View: v})
			original := m.View()
			if !strings.ContainsAny(original, "▘▝▖▗▌▐▞▚▛▜▙▟") {
				t.Fatal("faltan cuadrantes")
			}
			for _, want := range []int{1, 2, 0} {
				m, _ = send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
				out := m.View()
				if m.zoom != want || lipgloss.Width(out) != size[0] || lipgloss.Height(out) != size[1] || !strings.Contains(out, "◘") {
					t.Fatalf("vista %d, zoom %d, tamaño %v", v, want, size)
				}
				if (out == original) != (want == 0) {
					t.Fatalf("zoom %d no cambió o no volvió al original", want)
				}
			}
		}
	}
}
