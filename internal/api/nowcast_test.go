package api

import (
	"math"
	"testing"
	"time"
)

// storm arma un cuadro con una celda redonda: núcleo intenso de 6 km de radio
// rodeado de lluvia moderada hasta 14 km.
func storm(t time.Time, east, north float64) *RadarGrid {
	return NewRadarGrid(t, func(e, n float64) int {
		switch d := math.Hypot(e-east, n-north); {
		case d <= 6:
			return 4
		case d <= 14:
			return 2
		}
		return 0
	})
}

func TestAnalyzeApproaching(t *testing.T) {
	t0 := time.Date(2026, 11, 13, 18, 0, 0, 0, time.UTC)
	// La celda está al sudoeste y se mueve al noreste a 60 km/h (10 km cada 10 min por eje... ~85 km/h).
	nc := Analyze([]*RadarGrid{
		storm(t0, -60, -60),
		storm(t0.Add(10*time.Minute), -50, -50),
		storm(t0.Add(20*time.Minute), -40, -40),
	})
	if !nc.Near || nc.NearDir != "SO" || nc.NearLevel != 4 || nc.Overhead {
		t.Fatalf("núcleo: %+v", nc)
	}
	if !nc.Moving || nc.Toward != "NE" || math.Abs(nc.SpeedKmh-84.9) > 3 {
		t.Errorf("movimiento: %s a %.1f km/h", nc.Toward, nc.SpeedKmh)
	}
	// Centro a 56,6 km; el borde del núcleo (6 km) entra al radio de 8 km tras ~42,6 km: ~30 min.
	eta := nc.ETA.Sub(nc.Time).Minutes()
	if !nc.Approaching || nc.FromDir != "SO" || nc.ETALevel != 4 || eta < 24 || eta > 36 {
		t.Errorf("llegada: %+v (en %.0f min)", nc, eta)
	}
	if lvl, ok := nc.Threat(nc.Time.Add(5*time.Minute), time.Hour); !ok || lvl != 4 {
		t.Errorf("Threat = %d, %v", lvl, ok)
	}
	if _, ok := nc.Threat(nc.Time.Add(2*time.Hour), time.Hour); ok {
		t.Error("con el radar viejo no debería afirmar nada")
	}
}

func TestAnalyzeMissesAndLeaves(t *testing.T) {
	t0 := time.Date(2026, 11, 13, 18, 0, 0, 0, time.UTC)
	// Pasa de largo: va hacia el este, 60 km al sur.
	nc := Analyze([]*RadarGrid{storm(t0, -40, -60), storm(t0.Add(20*time.Minute), -20, -60)})
	if !nc.Near || !nc.Moving || nc.Toward != "E" || nc.Approaching {
		t.Errorf("pasa de largo: %+v", nc)
	}
	// Se aleja.
	nc = Analyze([]*RadarGrid{storm(t0, 20, 20), storm(t0.Add(20*time.Minute), 40, 40)})
	if nc.Approaching || nc.Overhead {
		t.Errorf("se aleja: %+v", nc)
	}
	// Encima.
	nc = Analyze([]*RadarGrid{storm(t0, 2, -2)})
	if lvl, ok := nc.Threat(t0, time.Hour); !nc.Overhead || !ok || lvl != 4 || nc.Moving {
		t.Errorf("encima: %+v", nc)
	}
}

func TestAnalyzeIgnoresNoise(t *testing.T) {
	t0 := time.Date(2026, 11, 13, 18, 0, 0, 0, time.UTC)
	// Cielo limpio, y un píxel intenso suelto (ruido): no es un núcleo.
	for _, g := range []*RadarGrid{
		NewRadarGrid(t0, func(e, n float64) int { return 0 }),
		NewRadarGrid(t0, func(e, n float64) int {
			if e == 10 && n == 10 {
				return 4
			}
			return 0
		}),
	} {
		if nc := Analyze([]*RadarGrid{g}); nc.Near || nc.Approaching || nc.Overhead {
			t.Errorf("no debería haber núcleos: %+v", nc)
		}
	}
}

func TestRecentRadarFallback(t *testing.T) {
	t0 := time.Unix(0, 0)
	nc := Analyze([]*RadarGrid{
		NewRadarGrid(t0, func(e, n float64) int { return 0 }),
		storm(t0.Add(10*time.Minute), -44, 0),
		storm(t0.Add(20*time.Minute), -34, 0),
	})
	if nc.Frames != 2 || !nc.Approaching || nc.ETA.Sub(nc.Time) != 20*time.Minute {
		t.Fatalf("último par: %+v", nc)
	}
}

func TestRadarDiagonalLimit(t *testing.T) {
	t0 := time.Unix(0, 0)
	nc := Analyze([]*RadarGrid{storm(t0, -50, -50), storm(t0.Add(10*time.Minute), -32, -32)})
	if nc.SpeedKmh > ncMaxKmh {
		t.Fatalf("velocidad %.1f", nc.SpeedKmh)
	}
}

func TestRadarFirstArrivalLevel(t *testing.T) {
	t0 := time.Unix(0, 0)
	for _, sign := range []float64{-1, 1} {
		frame := func(minutes int) *RadarGrid {
			return NewRadarGrid(t0.Add(time.Duration(minutes)*time.Minute), func(e, n float64) int {
				x := sign*e + float64(minutes)
				if math.Abs(n) > 4 || x < 40 || x > 72 {
					return 0
				}
				if x >= 64 {
					return 4
				}
				return 3
			})
		}
		nc := Analyze([]*RadarGrid{frame(0), frame(20)})
		if !nc.Approaching || nc.ETALevel != 3 || nc.ETA.Sub(nc.Time) != 12*time.Minute {
			t.Fatalf("frente: %+v", nc)
		}
	}
}

// Dos núcleos separados. El más grande domina la correlación de toda la imagen.
func twoStorms(t time.Time, west, north float64) *RadarGrid {
	return NewRadarGrid(t, func(e, n float64) int {
		switch {
		case math.Hypot(e-west, n) <= 6:
			return 4
		case math.Hypot(e, n-north) <= 10:
			return 3
		}
		return 0
	})
}

func TestIndependentArrival(t *testing.T) {
	t0 := time.Unix(0, 0)
	nc := Analyze([]*RadarGrid{
		twoStorms(t0, -60, 14),
		twoStorms(t0.Add(10*time.Minute), -50, 20),
		twoStorms(t0.Add(20*time.Minute), -40, 26),
	})
	// La más cercana se aleja al norte. La otra llega desde el oeste.
	if nc.NearDir != "N" || nc.Toward != "N" || !nc.Approaching || nc.FromDir != "O" || nc.ETALevel != 4 || nc.ETA.Sub(nc.Time) != 26*time.Minute {
		t.Fatalf("cercana %s hacia %s, llegada %v desde %s en %v", nc.NearDir, nc.Toward, nc.Approaching, nc.FromDir, nc.ETA.Sub(nc.Time))
	}
}

func TestNoBorrowedMotion(t *testing.T) {
	t0 := time.Unix(0, 0)
	frame := func(dt int) *RadarGrid {
		return NewRadarGrid(t0.Add(time.Duration(dt)*time.Minute), func(e, n float64) int {
			if math.Hypot(e+54-float64(dt), n-60) <= 12 {
				return 3
			}
			if dt > 0 && math.Hypot(e+34, n) <= 6 {
				return 4
			}
			return 0
		})
	}
	nc := Analyze([]*RadarGrid{frame(0), frame(10)})
	if !nc.Near || nc.Approaching || nc.Moving {
		t.Fatalf("núcleo nuevo con movimiento ajeno: llegada %v, velocidad %.1f", nc.Approaching, nc.SpeedKmh)
	}
}

func TestTrackAmbiguity(t *testing.T) {
	t0 := time.Unix(0, 0)
	pair := func(t time.Time) *RadarGrid {
		return NewRadarGrid(t, func(e, n float64) int {
			if math.Hypot(e+40, math.Abs(n)-10) <= 6 {
				return 4
			}
			return 0
		})
	}
	t1 := t0.Add(10 * time.Minute)
	for _, frames := range [][]*RadarGrid{
		{pair(t0), storm(t1, -30, 0)},
		{storm(t0, -40, 0), NewRadarGrid(t1, func(e, n float64) int {
			if math.Hypot(e+30, math.Abs(n)-10) <= 6 {
				return 4
			}
			return 0
		})},
	} {
		nc := Analyze(frames)
		if !nc.Near || nc.Approaching || nc.Frames != 1 {
			t.Fatalf("asociación ambigua: %+v", nc.Tracks)
		}
	}
}

func TestTrackTurn(t *testing.T) {
	t0 := time.Unix(0, 0)
	nc := Analyze([]*RadarGrid{storm(t0, -50, -10), storm(t0.Add(10*time.Minute), -50, 0), storm(t0.Add(20*time.Minute), -40, 0)})
	if nc.Frames != 2 || !nc.Approaching || nc.Toward != "E" || nc.ETA.Sub(nc.Time) != 26*time.Minute {
		t.Fatalf("giro: %+v", nc.Tracks)
	}
}

func TestSeparateArrivalLevels(t *testing.T) {
	t0 := time.Unix(0, 0)
	nc := Analyze([]*RadarGrid{twoStorms(t0, -50, 48), twoStorms(t0.Add(10*time.Minute), -40, 38)})
	if len(nc.Tracks) != 2 || nc.FromDir != "N" || nc.ETALevel != 3 || nc.ETA.Sub(nc.Time) != 20*time.Minute || nc.Tracks[1].FromDir != "O" || nc.Tracks[1].ETALevel != 4 {
		t.Fatalf("llegadas: %+v", nc.Tracks)
	}
	for minutes, want := range map[int]int{15: 0, 22: 3, 30: 4} {
		if got, _ := nc.Threat(nc.Time, time.Duration(minutes)*time.Minute); got != want {
			t.Errorf("en %d min: %d, esperaba %d", minutes, got, want)
		}
	}
}

func TestShortRadarIntervals(t *testing.T) {
	t0 := time.Unix(0, 0)
	nc := Analyze([]*RadarGrid{storm(t0, -48, 0), storm(t0.Add(4*time.Minute), -44, 0), storm(t0.Add(8*time.Minute), -40, 0)})
	if nc.Frames != 2 || !nc.Approaching || nc.SpeedKmh != 60 {
		t.Fatalf("cuadros rápidos: %+v", nc.Tracks)
	}
}
