package handlers

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

var dedicatedMapColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (a *App) DedicatedMapList(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListDedicatedMaps(r.Context(), true)
	d := a.base(r, "Peta Tematik")
	d["DedicatedMaps"] = list
	d["ActiveNav"] = "dedicated-maps"
	a.render(w, "page_dedicated_maps.html", d)
}

func (a *App) DedicatedMapDetail(w http.ResponseWriter, r *http.Request) {
	m, _ := a.Store.GetDedicatedMapBySlug(r.Context(), chi.URLParam(r, "slug"), true)
	if m == nil {
		http.NotFound(w, r)
		return
	}
	d := a.base(r, m.Name)
	d["DedicatedMap"] = m
	d["ActiveNav"] = "dedicated-maps"
	a.render(w, "page_dedicated_map.html", d)
}

func (a *App) AdminDedicatedMaps(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListDedicatedMaps(r.Context(), false)
	cats, _ := a.Store.ListCategories(r.Context(), true)
	d := a.base(r, "Peta Tematik")
	d["DedicatedMaps"] = list
	d["Categories"] = cats
	d["ActiveNav"] = "dedicated-maps"
	d["Edit"] = &models.DedicatedMap{IsActive: true, Color: "#06525c", Icon: "map", EventWindow: "1y"}
	if id := atoi64(r.URL.Query().Get("edit")); id > 0 {
		if m, _ := a.Store.GetDedicatedMap(r.Context(), id); m != nil {
			d["Edit"] = m
			d["IsEdit"] = true
		}
	}
	a.render(w, "page_admin_dedicated_maps.html", d)
}

func (a *App) AdminDedicatedMapSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := atoi64(r.FormValue("id"))
	back := "/admin/dedicated-maps"
	if id > 0 {
		back += "?edit=" + r.FormValue("id")
	}
	name := strings.TrimSpace(r.FormValue("name"))
	slug := store.Slugify(strings.TrimSpace(r.FormValue("slug")))
	if slug == "" {
		slug = store.Slugify(name)
	}
	m := &models.DedicatedMap{ID: id, Name: name, Slug: slug, Description: strings.TrimSpace(r.FormValue("description")), Icon: strings.TrimSpace(r.FormValue("icon")), Color: strings.TrimSpace(r.FormValue("color")), Region: strings.TrimSpace(r.FormValue("region")), CategoryID: atoi64(r.FormValue("category_id")), FacilityType: strings.TrimSpace(r.FormValue("facility_type")), EventWindow: strings.TrimSpace(r.FormValue("event_window")), IsActive: r.FormValue("is_active") == "1", SortOrder: int(atoi64(r.FormValue("sort_order")))}
	if m.Icon == "" {
		m.Icon = "map"
	}
	if m.Color == "" {
		m.Color = "#06525c"
	}
	if m.EventWindow == "" {
		m.EventWindow = "1y"
	}
	if m.Name == "" || m.Slug == "" {
		a.Auth.SetFlash(r, "error", "Nama dan slug peta wajib diisi.")
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	if !dedicatedMapColor.MatchString(m.Color) {
		a.Auth.SetFlash(r, "error", "Warna peta harus berupa kode hex 6 digit.")
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	if m.FacilityType != "" && !models.ValidFacilityType(m.FacilityType) {
		a.Auth.SetFlash(r, "error", "Jenis fasilitas tidak valid.")
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	if _, ok := models.EventWindows[m.EventWindow]; !ok {
		a.Auth.SetFlash(r, "error", "Rentang waktu tidak valid.")
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	var err error
	if id > 0 {
		err = a.Store.UpdateDedicatedMap(r.Context(), m)
	} else {
		_, err = a.Store.CreateDedicatedMap(r.Context(), m)
	}
	if err != nil {
		a.Auth.SetFlash(r, "error", "Peta tidak dapat disimpan: "+err.Error())
	} else {
		a.Auth.SetFlash(r, "success", "Peta tematik disimpan.")
		a.notifyMap("dedicated_map")
	}
	http.Redirect(w, r, "/admin/dedicated-maps", http.StatusSeeOther)
}

func (a *App) AdminDedicatedMapDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	if err := a.Store.DeleteDedicatedMap(r.Context(), id); err != nil {
		a.Auth.SetFlash(r, "error", "Peta tidak dapat dihapus: "+err.Error())
	} else {
		a.Auth.SetFlash(r, "success", "Peta tematik dihapus.")
		a.notifyMap("dedicated_map_delete")
	}
	http.Redirect(w, r, "/admin/dedicated-maps", http.StatusSeeOther)
}
