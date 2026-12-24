package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestHourlyEvidence(t *testing.T) {
	oldMain, oldEns := forecastURL, ensembleURL
	defer func() { forecastURL, ensembleURL = oldMain, oldEns }()
	times := `"time":["2026-10-24T15:00","2026-10-24T16:00","2026-10-24T17:00","2026-10-24T18:00","2026-10-24T19:00"]`
	forecastURL = fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("latitude"), ",") {
			http.Error(w, "sin datos regionales", http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, `{"hourly":{`+times+`,
        "cape_icon_seamless":[2100,2100,null,null,2100],
        "weather_code_icon_seamless":[95,95,3,99,95],
        "freezing_level_height_icon_seamless":[4000,4000,null,null,4000],
        "cape_gfs_seamless":[2100,2100,2100,null,2100],
        "weather_code_gfs_seamless":[95,95,95,null,95],
        "freezing_level_height_gfs_seamless":[5000,4000,4000,null,4000]}}`)
	}).URL
	ensembleURL = fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"hourly":{`+times)
		for i := range 20 {
			fmt.Fprintf(w, `,"cape_%d":[900,0,null,null,null],"precipitation_%d":[0,1,null,null,null]`, i, i)
		}
		fmt.Fprint(w, `,"cape_late":[null,null,null,null,900],"precipitation_late":[null,null,null,null,1]}}`)
	}).URL
	o, err := GetHailOutlook(context.Background(), Location{})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Hours) != 5 {
		t.Fatal(o.Hours)
	}
	h := o.Hours
	if h[0].Risk != HailLow || h[0].Downgraded {
		t.Errorf("isoterma propia: %+v", h[0])
	}
	if h[1].Prob != 0 || !h[1].Downgraded || h[1].Members != 20 {
		t.Errorf("energía y lluvia separadas: %+v", h[1])
	}
	if h[2].Models != 1 || h[2].Risk != HailLow {
		t.Errorf("CAPE ausente: %+v", h[2])
	}
	if !h[3].Explicit || h[3].Risk != HailHigh {
		t.Errorf("granizo explícito: %+v", h[3])
	}
	if h[4].Prob != 1 || h[4].Members != 1 || h[4].Downgraded {
		t.Errorf("miembros incompletos: %+v", h[4])
	}
}

func TestHailArea(t *testing.T) {
	oldMain, oldEns := forecastURL, ensembleURL
	defer func() { forecastURL, ensembleURL = oldMain, oldEns }()
	forecastURL = fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("latitude") != "-31.4000,-31.1752,-31.4000,-31.6248,-31.4000" || q.Get("longitude") != "-64.2000,-64.2000,-63.9366,-64.2000,-64.4634" {
			t.Errorf("puntos: %v", q)
		}
		fmt.Fprint(w, `[
        {"hourly":{"time":["2026-12-23T22:00","2026-12-23T23:00"],"weather_code_icon_seamless":[3,99],"cape_icon_seamless":[0,3000]}},
        {"hourly":{"time":["2026-12-23T22:00","2026-12-23T23:00"],"weather_code_icon_seamless":[99,3],"cape_icon_seamless":[3000,0]}},
        {"hourly":{"time":["2026-12-23T23:00"],"weather_code_icon_seamless":[96]}},
        {"utc_offset_seconds":3600,"hourly":{"time":["2026-12-24T00:00"],"weather_code_icon_seamless":[95],"cape_icon_seamless":[2000]}},
        {"hourly":{"time":["2026-12-23T22:00"],"weather_code_icon_seamless":[99]}}
        ]`)
	}).URL
	ensembleURL = fakeServer(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "{}") }).URL
	o, err := GetHailOutlook(context.Background(), Location{Latitude: -31.4, Longitude: -64.2})
	if err != nil {
		t.Fatal(err)
	}
	a := o.Area
	if a == nil || a.Time.Hour() != 23 || a.Center != HailHigh || len(a.Nearby) != 3 || a.Nearby["N"] != HailNone || a.Nearby["E"] != HailHigh || a.Nearby["S"] != HailModerate {
		t.Fatalf("comparación: %+v", a)
	}
	if _, ok := a.Nearby["O"]; ok {
		t.Error("no hay dato al oeste para las 23")
	}
}
