package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

// ---------- Wilayah (regions) ----------

func (a *App) AdminRegions(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListRegions(r.Context(), false)
	d := a.base(r, "Wilayah")
	d["Regions2"] = list
	unmapped := 0
	for _, region := range list {
		if region.IsActive && !region.HasPolygon() {
			unmapped++
		}
	}
	d["Unmapped"] = unmapped
	d["ActiveNav"] = "regions"
	d["Edit"] = &models.Region{IsActive: true, Color: "#0d6efd", SortOrder: len(list) + 1}
	if id := atoi64(r.URL.Query().Get("edit")); id > 0 {
		if reg, _ := a.Store.GetRegion(r.Context(), id); reg != nil {
			d["Edit"] = reg
			d["IsEdit"] = true
		}
	}
	a.render(w, "page_admin_regions.html", d)
}

func (a *App) AdminRegionSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := atoi64(r.FormValue("id"))
	name := strings.TrimSpace(r.FormValue("name"))
	slug := strings.TrimSpace(r.FormValue("slug"))
	if slug == "" {
		slug = store.Slugify(name)
	} else {
		slug = store.Slugify(slug)
	}

	reg := &models.Region{
		ID:        id,
		Name:      name,
		Slug:      slug,
		Color:     strings.TrimSpace(r.FormValue("color")),
		GeoJSON:   strings.TrimSpace(r.FormValue("geojson")),
		IsActive:  r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on",
		SortOrder: int(atoi64(r.FormValue("sort_order"))),
	}
	if reg.Color == "" {
		reg.Color = "#0d6efd"
	}
	if reg.Name == "" {
		a.Auth.SetFlash(r, "error", "Nama wilayah wajib.")
		http.Redirect(w, r, "/admin/regions", http.StatusSeeOther)
		return
	}
	// geojson is optional: wilayah can stay string-only until an admin draws it.
	if reg.GeoJSON != "" && !validGeoJSON(reg.GeoJSON) {
		a.Auth.SetFlash(r, "error", "GeoJSON tidak valid.")
		http.Redirect(w, r, "/admin/regions", http.StatusSeeOther)
		return
	}

	uid := a.Auth.UserID(r)
	if id > 0 {
		old, _ := a.Store.GetRegion(r.Context(), id)
		if err := a.Store.UpdateRegion(r.Context(), reg); err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			if old != nil && old.Name != reg.Name {
				_ = a.Store.RenameRegion(r.Context(), old.Name, reg.Name)
			}
			a.Store.LogAudit(r.Context(), &uid, "UPDATE", "regions", &id, "", reg.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Wilayah diperbarui.")
			a.notifyMap("region")
		}
	} else {
		newID, err := a.Store.CreateRegion(r.Context(), reg)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "CREATE", "regions", &newID, "", reg.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Wilayah ditambahkan.")
			a.notifyMap("region")
		}
	}
	http.Redirect(w, r, "/admin/regions", http.StatusSeeOther)
}

func (a *App) AdminRegionDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	reg, _ := a.Store.GetRegion(r.Context(), id)
	if reg != nil {
		var n int
		_ = a.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM reports WHERE region=?`, reg.Name).Scan(&n)
		if n > 0 {
			a.Auth.SetFlash(r, "error", "Wilayah masih dipakai "+strconv.Itoa(n)+" laporan. Nonaktifkan saja, atau ganti wilayah laporan dulu.")
			http.Redirect(w, r, "/admin/regions", http.StatusSeeOther)
			return
		}
	}
	_ = a.Store.DeleteRegion(r.Context(), id)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "regions", &id, "", "", a.clientIP(r), r.UserAgent())
	a.notifyMap("region_delete")
	a.Auth.SetFlash(r, "success", "Wilayah dihapus.")
	http.Redirect(w, r, "/admin/regions", http.StatusSeeOther)
}

// AdminResolveRegion lets the report/facility form prefill wilayah from a pin.
// GET /admin/api/resolve-region?lat=..&lng=..
func (a *App) AdminResolveRegion(w http.ResponseWriter, r *http.Request) {
	lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lng, err2 := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	w.Header().Set("Content-Type", "application/json")
	if err1 != nil || err2 != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "lat/lng tidak valid"})
		return
	}
	name := a.Store.ResolveRegionName(r.Context(), lat, lng)
	id := a.Store.ResolveRegionID(r.Context(), lat, lng)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":        name != "",
		"region":    name,
		"region_id": id,
	})
}

func validGeoJSON(s string) bool {
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return false
	}
	t, _ := v["type"].(string)
	switch t {
	case "Feature", "FeatureCollection", "Polygon", "MultiPolygon", "GeometryCollection":
		return true
	}
	return false
}

func atof(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}
