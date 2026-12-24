package api

import (
	"math"
	"time"
)

// RadarTrack describe un núcleo del último cuadro. Distancia y rumbo se
// miden al borde más cercano. Frames == 1 indica movimiento desconocido.
type RadarTrack struct {
	Km        float64
	Dir       string
	Level     int
	Frames    int
	SpeedKmh  float64
	Toward    string
	OverLevel int
	ETA       time.Time
	ETALevel  int
	FromDir   string
}

type radarCore struct {
	pixels []int
	x, y   float64 // centro en celdas, y hacia el sur
}

type coreFrame struct {
	grid  *RadarGrid
	label [ncN * ncN]int // 0 = fondo, índice del núcleo + 1 en otro caso
	cores []radarCore
}

// Componentes conexas con ocho vecinos. La lluvia débil entre dos núcleos
// no los une. Aplicamos el mismo filtro de ruido en todos los cuadros.
func splitCores(g *RadarGrid) *coreFrame {
	f := &coreFrame{grid: g}
	for k, v := range g.cells {
		if int(v) < NowcastStrong || f.label[k] != 0 || !clustered(g, k%ncN, k/ncN) {
			continue
		}
		c := radarCore{pixels: []int{k}}
		id := len(f.cores) + 1
		f.label[k] = id
		for head := 0; head < len(c.pixels); head++ {
			p := c.pixels[head]
			x, y := p%ncN, p/ncN
			c.x += float64(x)
			c.y += float64(y)
			for j := max(0, y-1); j <= min(ncN-1, y+1); j++ {
				for i := max(0, x-1); i <= min(ncN-1, x+1); i++ {
					q := j*ncN + i
					if f.label[q] == 0 && int(g.cells[q]) >= NowcastStrong && clustered(g, i, j) {
						f.label[q] = id
						c.pixels = append(c.pixels, q)
					}
				}
			}
		}
		c.x /= float64(len(c.pixels))
		c.y /= float64(len(c.pixels))
		f.cores = append(f.cores, c)
	}
	return f
}

type coreMatch struct {
	index         int
	dx, dy        int
	score, second float64
}

func (m *coreMatch) consider(i, dx, dy int, score float64) {
	if score > m.score {
		m.index, m.dx, m.dy, m.second, m.score = i, dx, dy, m.score, score
	} else {
		m.second = max(m.second, score)
	}
}

// No forzar una trayectoria ante dos candidatos casi equivalentes.
func (m coreMatch) clear() bool { return m.score >= 0.5 && m.score-m.second >= 0.08 }

// Buscamos el mejor solapamiento (coeficiente de Dice) alrededor de la
// diferencia de centros. La distancia desempata formas parecidas. Sólo se
// acepta una asociación si ambos núcleos se eligen mutuamente.
func matchCores(old, cur *coreFrame) []coreMatch {
	back := make([]coreMatch, len(cur.cores))
	forward := make([]coreMatch, len(old.cores))
	dt := cur.grid.Time.Sub(old.grid.Time).Minutes()
	if dt < 5 || dt > 45 {
		return back
	}
	reach := ncMaxKmh * dt / 60 / ncCellKm
	for i, a := range old.cores {
		for j, b := range cur.cores {
			if math.Hypot(b.x-a.x, b.y-a.y) > reach+0.5 {
				continue
			}
			cx, cy := int(math.Round(b.x-a.x)), int(math.Round(b.y-a.y))
			var best float64
			var sx, sy int
			for dy := cy - 1; dy <= cy+1; dy++ {
				for dx := cx - 1; dx <= cx+1; dx++ {
					d := math.Hypot(float64(dx), float64(dy))
					if d > reach {
						continue
					}
					n := 0
					for _, p := range a.pixels {
						x, y := p%ncN+dx, p/ncN+dy
						if x >= 0 && x < ncN && y >= 0 && y < ncN && cur.label[y*ncN+x] == j+1 {
							n++
						}
					}
					if n < 3 {
						continue
					}
					score := 2*float64(n)/float64(len(a.pixels)+len(b.pixels)) - 0.2*d/reach
					if score > best {
						best, sx, sy = score, dx, dy
					}
				}
			}
			if best == 0 {
				continue
			}
			// Para ecos pequeños exigimos lluvia coincidente alrededor.
			if min(len(a.pixels), len(b.pixels)) < ncMinWet && !wetSupport(old.grid, cur.grid, a, sx, sy) {
				continue
			}
			back[j].consider(i, sx, sy, best)
			forward[i].consider(j, sx, sy, best)
		}
	}
	for j, m := range back {
		if !m.clear() || !forward[m.index].clear() || forward[m.index].index != j {
			back[j] = coreMatch{}
		}
	}
	return back
}

func wetSupport(old, cur *RadarGrid, a radarCore, dx, dy int) bool {
	x, y := int(math.Round(a.x)), int(math.Round(a.y))
	n := 0
	for j := y - 3; j <= y+3; j++ {
		for i := x - 3; i <= x+3; i++ {
			if old.at(i, j) > 0 && cur.at(i+dx, j+dy) > 0 {
				n++
			}
		}
	}
	return n >= ncMinWet
}

// Velocidad en km/min. Usamos el intervalo largo sólo si el movimiento
// anterior predice el último desplazamiento con un error de hasta dos celdas.
func motion(frames []*coreFrame, links [][]coreMatch, index int) (vx, vy float64, count int) {
	count = 1
	var elapsed float64
	for k := len(frames) - 1; k > 0; k-- {
		m := links[k][index]
		if !m.clear() {
			break
		}
		dt := frames[k].grid.Time.Sub(frames[k-1].grid.Time).Minutes()
		x, y := float64(m.dx)*ncCellKm, -float64(m.dy)*ncCellKm
		if elapsed+dt > 45 || (count > 1 && math.Hypot(x-vx*dt, y-vy*dt) > 2*ncCellKm) {
			break
		}
		vx, vy = (vx*elapsed+x)/(elapsed+dt), (vy*elapsed+y)/(elapsed+dt)
		elapsed += dt
		count++
		index = m.index
	}
	return
}

func projectCore(cur *RadarGrid, c radarCore, vx, vy float64, count int) RadarTrack {
	tr := RadarTrack{Km: math.Inf(1), Frames: count, SpeedKmh: math.Hypot(vx, vy) * 60}
	if tr.SpeedKmh >= 5 {
		tr.Toward = bearing(vx, vy)
	}
	eta, intenseETA := math.Inf(1), math.Inf(1)
	for _, p := range c.pixels {
		lv := int(cur.cells[p])
		x, y := float64(p%ncN-ncHalf)*ncCellKm, float64(ncHalf-p/ncN)*ncCellKm
		d := math.Hypot(x, y)
		if d > ncHalf*ncCellKm {
			continue
		}
		if d < tr.Km || (d == tr.Km && lv > tr.Level) {
			tr.Km, tr.Dir, tr.Level = d, bearing(x, y), lv
		}
		if d <= ncHitKm {
			tr.OverLevel = max(tr.OverLevel, lv)
			continue
		}
		if tr.Toward == "" {
			continue
		}
		// Primera entrada del píxel al círculo de 8 km.
		v2 := vx*vx + vy*vy
		t := -(x*vx + y*vy) / v2
		if t <= 0 {
			continue
		}
		miss := math.Hypot(x+vx*t, y+vy*t)
		if miss > ncHitKm {
			continue
		}
		t -= math.Sqrt((ncHitKm*ncHitKm - miss*miss) / v2)
		if t > ncMaxETA {
			continue
		}
		if lv == 4 {
			intenseETA = min(intenseETA, t)
		}
		if t < eta {
			eta, tr.FromDir = t, bearing(x, y)
		}
	}
	if tr.OverLevel == 0 && !math.IsInf(eta, 1) {
		tr.ETA = cur.Time.Add(time.Duration(math.Round(eta * float64(time.Minute))))
		tr.ETALevel = NowcastStrong
		if intenseETA <= eta+10 {
			tr.ETALevel = 4
		}
	}
	return tr
}
