package render

import "chusmeteo/internal/geo"

// Un bit por cuadrante en orden de lectura. Los dos colores ANSI cambian
// en cada carácter. El 0 y el 15 son celdas de un solo color.
var quadrants = [...]rune{' ', '▘', '▝', '▀', '▖', '▌', '▞', '▛', '▗', '▚', '▐', '▜', '▄', '▙', '▟', '█'}

// tile reduce cuatro muestras a los dos colores disponibles. Conserva la
// intensidad máxima del radar en su cuadrante, incluso si ocupa un solo píxel.
func tile(px [4]Color, radar bool) (bg, fg Color, mask int) {
	count := func(c Color) int {
		n := 0
		for _, v := range px {
			if v == c {
				n++
			}
		}
		return n
	}
	bg = px[0]
	if px[1] == bg && px[2] == bg && px[3] == bg {
		return bg, bg, 0
	}
	if radar {
		for i := len(RadarBands) - 1; i > 0; i-- {
			if c := RadarBands[i].Color; count(c) > 0 {
				fg = c
				break
			}
		}
	}
	most := 0
	for _, c := range px {
		if n := count(c); c != fg && n > most {
			bg, most = c, n
		}
	}
	if fg == "" {
		most = 0
		for _, c := range px {
			if n := count(c); c != bg && n > most {
				fg, most = c, n
			}
		}
	}
	for i, c := range px {
		if c == fg {
			mask |= 1 << i
		}
	}
	return
}

// PackMap transforma un raster de doble ancho en una pantalla de terminal.
// El color de fondo queda disponible para colocar marcas de alto contraste.
func PackMap(src *Canvas, radar bool) *Canvas {
	out := New((src.W+1)/2, src.H, src.BG)
	for y := 0; y < out.H; y += 2 {
		below := min(y+1, src.H-1)
		for x := 0; x < out.W; x++ {
			i := 2 * x
			px := [4]Color{src.At(i, y), src.At(i+1, y), src.At(i, below), src.At(i+1, below)}
			bg, fg, mask := tile(px, radar)
			if mask != 0 {
				// Si una marca reemplaza el glifo, el eco más intenso debe
				// seguir visible como fondo. Invertir ambos colores y la máscara
				// conserva exactamente los mismos cuadrantes.
				if radar && isEcho(fg) {
					bg, fg, mask = fg, bg, 15-mask
				}
				out.Mark(x, y, Mark{Rune: quadrants[mask], FG: fg})
			}
			out.Set(x, y, bg)
			out.Set(x, y+1, bg)
		}
	}
	return out
}

func isEcho(c Color) bool {
	for _, band := range RadarBands[1:] {
		if c == band.Color {
			return true
		}
	}
	return false
}

// CityLabel comprueba las tres letras antes de escribir. En radar, cualquier
// eco bajo el texto tiene prioridad. Las marcas de los puntos siempre quedan.
func CityLabel(c *Canvas, p geo.Projection, city geo.City, radar bool) {
	x, y := p.ToPixel(city.LatLon)
	if !c.in(x, y) || p.PixelsPerDegree() < DetailScale {
		return
	}
	for i := range city.Short {
		col := x + 1 + i
		m := c.marks[[2]int{col, y / 2}]
		if !c.in(col, y) || (m.Rune != 0 && m.FG == "") || (radar && isEcho(c.At(col, y))) {
			return
		}
	}
	for i, r := range city.Short {
		c.Mark(x+1+i, y, Mark{Rune: r})
	}
}
