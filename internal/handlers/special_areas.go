package handlers

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
	"civil-defense/internal/upload"
)

// ---------- Public: /gang /risk /eco ----------

func (a *App) SpecialAreaList(w http.ResponseWriter, r *http.Request) {
	typeKey := chi.URLParam(r, "type")
	meta, ok := models.SpecialAreaTypeByKey(typeKey)
	if !ok {
		http.NotFound(w, r)
		return
	}
	list, _ := a.Store.ListSpecialAreas(r.Context(), typeKey, true)
	d := a.base(r, meta.Label)
	d["AreaType"] = meta
	d["Areas"] = list
	d["ActiveNav"] = typeKey
	a.render(w, "page_special_list.html", d)
}

func (a *App) SpecialAreaDetail(w http.ResponseWriter, r *http.Request) {
	typeKey := chi.URLParam(r, "type")
	meta, ok := models.SpecialAreaTypeByKey(typeKey)
	if !ok {
		http.NotFound(w, r)
		return
	}
	slug := chi.URLParam(r, "slug")
	area, err := a.Store.GetSpecialAreaBySlug(r.Context(), typeKey, slug)
	if err != nil || area == nil || !area.IsActive {
		a.Auth.SetFlash(r, "error", "Area tidak ditemukan.")
		http.Redirect(w, r, "/"+typeKey, http.StatusSeeOther)
		return
	}
	n, _ := a.Store.CountReportsInSpecialArea(r.Context(), area.ID)
	d := a.base(r, area.Name)
	d["AreaType"] = meta
	d["Area"] = area
	d["ReportCount"] = n
	d["ActiveNav"] = typeKey
	a.render(w, "page_special_detail.html", d)
}

// ---------- Admin: /admin/special-areas ----------

func (a *App) AdminSpecialAreas(w http.ResponseWriter, r *http.Request) {
	typeKey := r.URL.Query().Get("type")
	if !models.ValidSpecialAreaType(typeKey) {
		typeKey = "gang"
	}
	list, _ := a.Store.ListSpecialAreas(r.Context(), typeKey, false)
	meta, _ := models.SpecialAreaTypeByKey(typeKey)

	d := a.base(r, "Area Khusus")
	d["AreaType"] = meta
	d["TypeKey"] = typeKey
	d["AreaTypes"] = models.SpecialAreaTypes
	d["Areas"] = list
	d["Counts"] = a.Store.CountSpecialAreaTypes(r.Context())
	d["ActiveNav"] = "special-areas"
	d["Edit"] = &models.SpecialArea{
		Type:      typeKey,
		IsActive:  true,
		Color:     meta.Color,
		SortOrder: len(list) + 1,
	}
	if id := atoi64(r.URL.Query().Get("edit")); id > 0 {
		if area, _ := a.Store.GetSpecialArea(r.Context(), id); area != nil {
			d["Edit"] = area
			d["IsEdit"] = true
			if m, ok := models.SpecialAreaTypeByKey(area.Type); ok {
				d["AreaType"] = m
				d["TypeKey"] = area.Type
			}
		}
	}
	a.render(w, "page_admin_special_areas.html", d)
}

func (a *App) AdminSpecialAreaSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(upload.MaxSize + 1024*1024); err != nil {
		_ = r.ParseForm()
	}
	id := atoi64(r.FormValue("id"))
	typeKey := r.FormValue("type")
	if !models.ValidSpecialAreaType(typeKey) {
		a.Auth.SetFlash(r, "error", "Tipe area tidak valid.")
		http.Redirect(w, r, "/admin/special-areas", http.StatusSeeOther)
		return
	}
	meta, _ := models.SpecialAreaTypeByKey(typeKey)
	backURL := "/admin/special-areas?type=" + typeKey

	name := strings.TrimSpace(r.FormValue("name"))
	slug := strings.TrimSpace(r.FormValue("slug"))
	if slug == "" {
		slug = store.Slugify(name)
	} else {
		slug = store.Slugify(slug)
	}

	area := &models.SpecialArea{
		ID:        id,
		Type:      typeKey,
		Name:      name,
		Slug:      slug,
		Color:     strings.TrimSpace(r.FormValue("color")),
		GeoJSON:   strings.TrimSpace(r.FormValue("geojson")),
		Title:     strings.TrimSpace(r.FormValue("title")),
		BodyHTML:  r.FormValue("body_html"),
		IsActive:  r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on",
		SortOrder: int(atoi64(r.FormValue("sort_order"))),
	}
	if area.Color == "" {
		area.Color = meta.Color
	}
	if area.Title == "" {
		area.Title = name
	}
	if area.Name == "" || area.GeoJSON == "" {
		a.Auth.SetFlash(r, "error", "Nama dan gambar perimeter wajib.")
		http.Redirect(w, r, backURL, http.StatusSeeOther)
		return
	}
	if !validGeoJSON(area.GeoJSON) {
		a.Auth.SetFlash(r, "error", "GeoJSON tidak valid.")
		http.Redirect(w, r, backURL, http.StatusSeeOther)
		return
	}

	// keep the old photo unless replaced or explicitly removed
	if id > 0 {
		if old, _ := a.Store.GetSpecialArea(r.Context(), id); old != nil {
			area.PhotoPath = old.PhotoPath
		}
	}
	if f, hdr, err := r.FormFile("photo"); err == nil {
		_ = f.Close()
		path, err := upload.SaveImage(hdr, a.Cfg.UploadDir)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
			http.Redirect(w, r, backURL, http.StatusSeeOther)
			return
		}
		if path != "" {
			if area.PhotoPath != "" {
				upload.DeleteIfExists(a.Cfg.UploadDir, area.PhotoPath)
			}
			area.PhotoPath = path
		}
	}
	if r.FormValue("remove_photo") == "1" && area.PhotoPath != "" {
		upload.DeleteIfExists(a.Cfg.UploadDir, area.PhotoPath)
		area.PhotoPath = ""
	}

	uid := a.Auth.UserID(r)
	if id > 0 {
		if err := a.Store.UpdateSpecialArea(r.Context(), area); err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "UPDATE", "special_areas", &id, "", area.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Area diperbarui.")
			a.notifyMap("special_area")
		}
	} else {
		newID, err := a.Store.CreateSpecialArea(r.Context(), area)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "CREATE", "special_areas", &newID, "", area.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Area ditambahkan.")
			a.notifyMap("special_area")
		}
	}
	http.Redirect(w, r, backURL, http.StatusSeeOther)
}

func (a *App) AdminSpecialAreaDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	backURL := "/admin/special-areas"
	if area, _ := a.Store.GetSpecialArea(r.Context(), id); area != nil {
		backURL += "?type=" + area.Type
		if area.PhotoPath != "" {
			upload.DeleteIfExists(a.Cfg.UploadDir, area.PhotoPath)
		}
	}
	_ = a.Store.DeleteSpecialArea(r.Context(), id)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "special_areas", &id, "", "", a.clientIP(r), r.UserAgent())
	a.notifyMap("special_area_delete")
	a.Auth.SetFlash(r, "success", "Area dihapus.")
	http.Redirect(w, r, backURL, http.StatusSeeOther)
}
