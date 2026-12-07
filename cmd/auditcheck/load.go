package main

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	i := int(math.Ceil(p*float64(len(values)))) - 1
	if i < 0 {
		i = 0
	}
	return values[i]
}

// readers mantiene lectores concurrentes de fondo hasta cancelar ctx.
func (a *audit) readers(ctx context.Context, n int, paths []string) (func() map[string]any, func()) {
	var total, failures atomic.Int64
	var mu sync.Mutex
	codes := map[string]int{}
	var wg sync.WaitGroup
	loadCtx, cancel := context.WithCancel(ctx)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := i; loadCtx.Err() == nil; j++ {
				r := a.do(loadCtx, "GET", paths[j%len(paths)], bearer(a.client), nil, "")
				if loadCtx.Err() != nil {
					return
				}
				total.Add(1)
				if r.Status != 200 {
					failures.Add(1)
					mu.Lock()
					codes[r.summary()]++
					mu.Unlock()
				}
			}
		}(i)
	}
	stop := func() { cancel(); wg.Wait() }
	stats := func() map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return map[string]any{"readers": n, "requests": total.Load(), "non200": failures.Load(), "non200ByStatus": codes}
	}
	return stats, stop
}

type freshResult struct {
	Vehicle    string  `json:"vehicleId"`
	Transition string  `json:"transition"`
	Ms         float64 `json:"msFromWrite"`
	OK         bool    `json:"ok"`
	Error      string  `json:"error,omitempty"`
}

// freshness escribe vehículos en paralelo mientras lectores concurrentes cargan
// búsqueda y fichas; mide desde antes de cada escritura hasta su visibilidad.
func (a *audit) freshness(ctx context.Context) error {
	const s = "freshness"
	brand := "AuditFresh" + a.run
	search := "/v1/vehicles/search?brand=" + url.QueryEscape(brand) + "&page=1&pageSize=50&sort=price_asc"
	stats, stop := a.readers(ctx, a.freshReaders, []string{"/v1/vehicles/search?page=1&pageSize=10&sort=price_asc", "/v1/vehicles/auto-001", "/v1/vehicles?page=1&pageSize=10", search})
	defer stop()
	_ = pause(ctx, time.Second)
	var mu sync.Mutex
	var results []freshResult
	add := func(r freshResult) {
		mu.Lock()
		results = append(results, r)
		mu.Unlock()
	}
	visible := func(ctx context.Context, id string, want func(*vehicle) bool, started time.Time) (float64, error) {
		deadline := started.Add(5 * time.Second)
		for {
			r := a.do(ctx, "GET", search, bearer(a.client), nil, "")
			var page struct {
				Items []vehicle `json:"items"`
			}
			if r.Status == 200 && r.decode(&page) == nil {
				var found *vehicle
				for i := range page.Items {
					if page.Items[i].ID == id {
						found = &page.Items[i]
					}
				}
				if want(found) {
					return ms(time.Since(started)), nil
				}
			}
			if time.Now().After(deadline) {
				return ms(time.Since(started)), fmt.Errorf("no visible en 5 s (última respuesta %s)", r.summary())
			}
			_ = pause(ctx, 50*time.Millisecond)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < a.freshVehicles; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			started := time.Now()
			v, err := a.newVehicle(ctx, brand)
			if err != nil {
				add(freshResult{Transition: "alta", Error: err.Error()})
				return
			}
			elapsed, err := visible(ctx, v.ID, func(f *vehicle) bool { return f != nil && f.Active && f.Version == v.Version }, started)
			add(freshResult{Vehicle: v.ID, Transition: "alta", Ms: elapsed, OK: err == nil, Error: errText(err)})
			v.DailyRateMinor += int64(1000 * (i + 1))
			started = time.Now()
			r := a.do(ctx, "PUT", "/v1/vehicles/"+v.ID, bearer(a.admin), v, "")
			var updated vehicle
			if r.Status != 200 || r.decode(&updated) != nil {
				add(freshResult{Vehicle: v.ID, Transition: "modificación", Error: r.summary()})
				return
			}
			elapsed, err = visible(ctx, v.ID, func(f *vehicle) bool {
				return f != nil && f.Version == updated.Version && f.DailyRateMinor == updated.DailyRateMinor
			}, started)
			add(freshResult{Vehicle: v.ID, Transition: "modificación", Ms: elapsed, OK: err == nil, Error: errText(err)})
			updated.Active = false
			started = time.Now()
			r = a.do(ctx, "PUT", "/v1/vehicles/"+v.ID, bearer(a.admin), updated, "")
			if r.Status != 200 {
				add(freshResult{Vehicle: v.ID, Transition: "baja", Error: r.summary()})
				return
			}
			elapsed, err = visible(ctx, v.ID, func(f *vehicle) bool { return f == nil }, started)
			add(freshResult{Vehicle: v.ID, Transition: "baja", Ms: elapsed, OK: err == nil, Error: errText(err)})
		}(i)
	}
	wg.Wait()
	stop()
	load := stats()
	byTransition := map[string][]float64{}
	failed := 0
	for _, r := range results {
		if !r.OK {
			failed++
			continue
		}
		byTransition[r.Transition] = append(byTransition[r.Transition], r.Ms)
	}
	metrics := map[string]any{"vehicles": a.freshVehicles, "backgroundLoad": load, "results": results}
	for t, values := range byTransition {
		sort.Float64s(values)
		metrics[t] = map[string]float64{"n": float64(len(values)), "p50Ms": percentile(values, .5), "p95Ms": percentile(values, .95), "maxMs": values[len(values)-1]}
	}
	a.report.Metrics["freshness"] = metrics
	expected := a.freshVehicles * 3
	a.record(s, fmt.Sprintf("altas_modificaciones_bajas_%d_vehiculos_bajo_%d_lectores", a.freshVehicles, a.freshReaders), failed == 0 && len(results) == expected,
		fmt.Sprintf("%d transiciones visibles en < 5 s desde antes de la escritura", expected),
		fmt.Sprintf("ok=%d fallidas=%d; alta=%v modificación=%v baja=%v; carga de fondo=%v", len(results)-failed, failed, metrics["alta"], metrics["modificación"], metrics["baja"], load), nil)
	return nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// load ejecuta carga cerrada y clasifica cada 503 por código, mensaje e instancia.
func (a *audit) load(ctx context.Context) error {
	const s = "load"
	var stages []map[string]any
	for _, level := range a.loadLevels {
		var mu sync.Mutex
		latencies := make([]float64, 0, 100000)
		classes := map[string]int{}
		transport := 0
		var wg sync.WaitGroup
		var next atomic.Int64
		paths := strings.Fields(a.loadPath)
		until := time.Now().Add(a.loadDuration)
		started := time.Now()
		for i := 0; i < level; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for ctx.Err() == nil {
					n := int(next.Add(1) - 1)
					if (a.loadOnce && n >= len(paths)) || (!a.loadOnce && !time.Now().Before(until)) {
						return
					}
					r := a.do(ctx, "GET", paths[n%len(paths)], bearer(a.client), nil, "")
					mu.Lock()
					latencies = append(latencies, r.ElapsedMs)
					switch {
					case r.transport:
						transport++
						mu.Unlock()
						_ = pause(ctx, 10*time.Millisecond)
						continue
					case r.Status == 200:
						classes["200"]++
					default:
						classes[fmt.Sprintf("%d %s «%s» instancia=%s", r.Status, r.Code, r.Message, r.Instance)]++
					}
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		elapsed := time.Since(started).Seconds()
		sort.Float64s(latencies)
		stage := map[string]any{"concurrency": level, "requests": len(latencies), "rps": float64(len(latencies)) / elapsed, "ok200": classes["200"], "successRps": float64(classes["200"]) / elapsed,
			"p50Ms": percentile(latencies, .5), "p95Ms": percentile(latencies, .95), "p99Ms": percentile(latencies, .99), "transportErrors": transport, "responses": classes}
		stages = append(stages, stage)
		fmt.Printf("INFO load concurrencia=%d solicitudes=%d rps=%.1f p95=%.2fms clases=%v transporte=%d\n", level, len(latencies), stage["rps"], stage["p95Ms"], classes, transport)
		_ = pause(ctx, 3*time.Second)
	}
	path := a.loadPath
	if n := len(strings.Fields(a.loadPath)); n > 1 {
		path = fmt.Sprintf("%d rutas en turno (%s ...)", n, strings.Fields(a.loadPath)[0])
	}
	a.report.Metrics["load"] = map[string]any{"path": path, "once": a.loadOnce, "role": "client", "stageSeconds": a.loadDuration.Seconds(), "stages": stages, "model": "carga cerrada local; generador y servicios en el mismo equipo"}
	a.info(s, "clasificacion_503", "ver metrics.load.stages[].responses", nil)
	return nil
}
