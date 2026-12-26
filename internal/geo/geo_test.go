package geo

import "testing"

func TestInArgentina(t *testing.T) {
	cases := []struct {
		name string
		pt   LatLon
		want bool
	}{
		{"Córdoba", LatLon{-31.42, -64.18}, true},
		{"Buenos Aires", LatLon{-34.70, -58.50}, true},
		{"Ushuaia", LatLon{-54.75, -68.0}, true},
		{"Malvinas", LatLon{-51.75, -58.8}, true},
		{"Salta", LatLon{-24.79, -65.41}, true},
		{"Posadas", LatLon{-27.45, -55.9}, true},
		{"Santiago de Chile", LatLon{-33.45, -70.66}, false},
		{"Montevideo", LatLon{-34.90, -56.16}, false},
		{"Asunción", LatLon{-25.26, -57.40}, false},
		{"Mar abierto", LatLon{-45.0, -60.0}, false},
	}
	for _, c := range cases {
		if got := InArgentina(c.pt); got != c.want {
			t.Errorf("%s: InArgentina = %v, want %v", c.name, got, c.want)
		}
	}
}

// Todas las ciudades de referencia tienen que caer adentro del contorno.
func TestCitiesInside(t *testing.T) {
	for _, c := range Cities {
		if !InArgentina(c.LatLon) {
			t.Errorf("%s quedó fuera del contorno", c.Name)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		name, country, province string
		pt                      LatLon
	}{
		{"Córdoba", "Argentina", "Córdoba", LatLon{-31.42, -64.18}},
		{"Mendoza", "Argentina", "Mendoza", LatLon{-32.89, -68.84}},
		{"Malvinas", "Argentina", "Tierra del Fuego", LatLon{-51.75, -58.8}},
		{"Santiago de Chile", "Chile", "", LatLon{-33.45, -70.66}},
		{"Montevideo", "Uruguay", "", LatLon{-34.85, -56.17}},
		{"Asunción", "Paraguay", "", LatLon{-25.28, -57.63}},
		{"Mar abierto", "", "", LatLon{-45.0, -60.0}},
	}
	for _, c := range cases {
		ci, pi := Locate(c.pt)
		gotC, gotP := "", ""
		if ci >= 0 {
			gotC = Countries()[ci].Name
		}
		if pi >= 0 {
			gotP = Provinces()[pi].Name
		}
		if gotC != c.country || gotP != c.province {
			t.Errorf("%s: Locate = (%q, %q), want (%q, %q)", c.name, gotC, gotP, c.country, c.province)
		}
	}
}

func TestProvincesLoaded(t *testing.T) {
	if n := len(Provinces()); n != 24 {
		t.Errorf("esperaba 24 jurisdicciones, hay %d", n)
	}
}

func TestGridSize(t *testing.T) {
	// Lo que importa es no pasarnos del cupo de Open-Meteo (~10k "llamadas"/día,
	// y cada coordenada cuenta). Con 2.5° quedan ~40-55 puntos.
	n := len(Grid(2.5))
	if n < 30 || n > 70 {
		t.Errorf("Grid(2.5) = %d puntos, esperaba 30..70", n)
	}
}

func TestProjectionRoundTrip(t *testing.T) {
	p := NewProjection(40, 60)
	if p.W > 40 || p.H > 60 || p.W < 10 {
		t.Fatalf("proyección fuera de rango: %dx%d", p.W, p.H)
	}
	x, y := p.ToPixel(LatLon{-31.42, -64.18})
	back := p.ToLatLon(x, y)
	if d := back.Lat + 31.42; d > p.DegPerPixel() || d < -p.DegPerPixel() {
		t.Errorf("lat ida y vuelta: %v", back)
	}
}

func TestBoxProjection(t *testing.T) {
	b := Box{North: -29.3, South: -33.5, East: -61.6, West: -66.7}
	p := NewBoxProjection(b, 80, 80)
	cba := LatLon{Lat: -31.42, Lon: -64.18}
	x, y := p.ToPixel(cba)
	if x < 0 || y < 0 || x >= p.W || y >= p.H {
		t.Fatalf("Córdoba cae fuera del zoom: %d,%d en %dx%d", x, y, p.W, p.H)
	}
	back := p.ToLatLon(x, y)
	if d := p.DegPerPixel(); abs(back.Lat-cba.Lat) > d || abs(back.Lon-cba.Lon) > 2*d {
		t.Errorf("ida y vuelta: %+v", back)
	}
	if x, _ := p.ToPixel(LatLon{Lat: -31, Lon: -66.71}); x >= 0 {
		t.Errorf("un punto al oeste del borde debería dar x negativo, dio %d", x)
	}
	if !b.Has(cba) || b.Has(LatLon{Lat: -34.6, Lon: -58.4}) {
		t.Error("Box.Has")
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestMapSamplingAndZoom(t *testing.T) {
	p := NewProjection(50, 80)
	at := Cities[4].LatLon
	zoom := p.Zoom(at, 2)
	x, y := zoom.ToPixel(at)
	if x < zoom.W/2-1 || x > zoom.W/2+1 || y < zoom.H/2-1 || y > zoom.H/2+1 {
		t.Fatalf("centro %d,%d", x, y)
	}
	for _, p := range []Projection{p, zoom, p.Zoom(Cities[11].LatLon, 4)} {
		fine := p.DoubleX()
		if fine.W != 2*p.W || fine.H != p.H {
			t.Fatal("dimensiones")
		}
		for i := range fine.W {
			x, y := p.ToPixel(fine.ToLatLon(i, 12))
			if x != i/2 || y != 12 {
				t.Fatalf("muestra %d fuera de celda: %d,%d", i, x, y)
			}
		}
	}
}
