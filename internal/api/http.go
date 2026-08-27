package api

import (
	"encoding/json"
	"example.com/precision-time-control-plane/internal/application"
	"example.com/precision-time-control-plane/internal/domain"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	svc *application.Service
	log *slog.Logger
}

func NewHandler(s *application.Service, l *slog.Logger) http.Handler {
	s.Seed()
	return &Handler{svc: s, log: l}
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/healthz" {
		write(w, 200, map[string]any{"status": "ok"})
		return
	}
	if r.URL.Path == "/readyz" {
		write(w, 200, map[string]any{"status": "ready"})
		return
	}
	if r.URL.Path == "/api/v1/quality/snapshots" && r.Method == "POST" {
		var x struct {
			OffsetNS float64 `json:"offset_ns"`
			DelayNS  float64 `json:"delay_ns"`
		}
		if json.NewDecoder(r.Body).Decode(&x) != nil {
			writeErr(w, 400, "invalid json")
			return
		}
		q, _ := h.svc.Snapshot(x.OffsetNS, x.DelayNS)
		write(w, 200, q)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
		writeErr(w, 404, "not found")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 {
		writeErr(w, 404, "not found")
		return
	}
	resource := parts[2]
	switch resource {
	case "time-domains":
		h.domains(w, r)
	case "clocks":
		h.clocks(w, r)
	case "ports":
		h.ports(w, r)
	case "sources":
		h.sources(w, r)
	case "leap-events":
		h.leaps(w, r)
	case "intents":
		h.intents(w, r, parts)
	case "quality":
		if len(parts) > 3 && parts[3] == "anomalies" {
			write(w, 200, h.svc.Store.ListAnomalies())
		} else {
			writeErr(w, 404, "not found")
		}
	case "audit":
		write(w, 200, h.svc.Store.ListAudit())
	default:
		writeErr(w, 404, "not found")
	}
}
func (h *Handler) domains(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		write(w, 200, h.svc.Store.ListDomains())
		return
	}
	var d domain.TimeDomain
	if json.NewDecoder(r.Body).Decode(&d) != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	x, e := h.svc.CreateDomain(d)
	if e != nil {
		writeErr(w, 400, e.Error())
		return
	}
	h.svc.Audit("domain.created", x)
	write(w, 201, x)
}
func (h *Handler) clocks(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		write(w, 200, h.svc.Store.ListClocks())
		return
	}
	var x domain.Clock
	if json.NewDecoder(r.Body).Decode(&x) != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	v, e := h.svc.RegisterClock(x)
	if e != nil {
		writeErr(w, 400, e.Error())
		return
	}
	h.svc.Audit("clock.registered", v)
	write(w, 201, v)
}
func (h *Handler) ports(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		write(w, 200, h.svc.Store.ListPorts())
		return
	}
	var x domain.ClockPort
	if json.NewDecoder(r.Body).Decode(&x) != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	v, e := h.svc.RegisterPort(x)
	if e != nil {
		writeErr(w, 400, e.Error())
		return
	}
	write(w, 201, v)
}
func (h *Handler) sources(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		write(w, 200, h.svc.Store.ListSources())
		return
	}
	var x domain.Source
	if json.NewDecoder(r.Body).Decode(&x) != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	v, e := h.svc.RegisterSource(x)
	if e != nil {
		writeErr(w, 400, e.Error())
		return
	}
	write(w, 201, v)
}
func (h *Handler) leaps(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		write(w, 200, h.svc.Store.ListLeaps())
		return
	}
	var x domain.LeapEvent
	if json.NewDecoder(r.Body).Decode(&x) != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	v, e := h.svc.AddLeap(x)
	if e != nil {
		writeErr(w, 400, e.Error())
		return
	}
	write(w, 201, v)
}
func (h *Handler) intents(w http.ResponseWriter, r *http.Request, p []string) {
	if r.Method == "GET" {
		if len(p) > 3 {
			if x, ok := h.svc.Store.GetIntent(p[3]); ok {
				write(w, 200, x)
			} else {
				writeErr(w, 404, "not found")
			}
			return
		}
		write(w, 200, map[string]any{"acks": h.svc.Store.ListAcks()})
		return
	}
	if len(p) > 3 && len(p) > 4 && p[4] == "publish" {
		x, e := h.svc.PublishIntent(p[3])
		if e != nil {
			writeErr(w, 409, e.Error())
			return
		}
		write(w, 200, x)
		return
	}
	if len(p) > 3 && len(p) > 4 && p[4] == "ack" {
		var a domain.Ack
		if json.NewDecoder(r.Body).Decode(&a) != nil {
			writeErr(w, 400, "invalid json")
			return
		}
		a.IntentID = p[3]
		if e := h.svc.AckIntent(a); e != nil {
			writeErr(w, 400, e.Error())
			return
		}
		write(w, 202, a)
		return
	}
	var x domain.Intent
	if json.NewDecoder(r.Body).Decode(&x) != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	v, e := h.svc.CreateIntent(x)
	if e != nil {
		writeErr(w, 400, e.Error())
		return
	}
	write(w, 201, v)
}
func write(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeErr(w http.ResponseWriter, status int, msg string) {
	write(w, status, map[string]any{"error": map[string]string{"code": http.StatusText(status), "message": msg}, "at": time.Now().UTC()})
}
