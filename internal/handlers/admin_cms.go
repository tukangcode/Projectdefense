package handlers

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

// ---------- Contacts ----------

func (a *App) AdminContacts(w http.ResponseWriter, r *http.Request) {
	list, _, _ := a.Store.ListEmergencyContactsAdmin(r.Context(), false, 500, 0)
	d := a.base(r, "Kontak Darurat")
	d["Contacts"] = list
	d["ActiveNav"] = "contacts"
	d["Edit"] = &models.EmergencyContact{IsActive: true, Region: "Semua Wilayah"}
	if id := atoi64(r.URL.Query().Get("edit")); id > 0 {
		if c, _ := a.Store.GetEmergencyContact(r.Context(), id); c != nil {
			d["Edit"] = c
			d["IsEdit"] = true
		}
	}
	a.render(w, "page_admin_contacts.html", d)
}

func (a *App) AdminContactSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := atoi64(r.FormValue("id"))
	c := &models.EmergencyContact{
		ID:        id,
		Name:      strings.TrimSpace(r.FormValue("name")),
		Phone:     strings.TrimSpace(r.FormValue("phone")),
		Category:  strings.TrimSpace(r.FormValue("category")),
		Region:    strings.TrimSpace(r.FormValue("region")),
		Address:   strings.TrimSpace(r.FormValue("address")),
		PicName:   strings.TrimSpace(r.FormValue("pic_name")),
		Notes:     strings.TrimSpace(r.FormValue("notes")),
		IsActive:  r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on",
		SortOrder: int(atoi64(r.FormValue("sort_order"))),
	}
	if c.Region == "" {
		c.Region = "Semua Wilayah"
	}
	if c.Name == "" || c.Phone == "" {
		a.Auth.SetFlash(r, "error", "Nama dan telepon wajib.")
		http.Redirect(w, r, "/admin/contacts", http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	if id > 0 {
		_ = a.Store.UpdateEmergencyContact(r.Context(), c)
		a.Store.LogAudit(r.Context(), &uid, "UPDATE", "emergency_contacts", &id, "", c.Name, a.clientIP(r), r.UserAgent())
		a.Auth.SetFlash(r, "success", "Kontak diperbarui.")
	} else {
		newID, err := a.Store.CreateEmergencyContact(r.Context(), c)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "CREATE", "emergency_contacts", &newID, "", c.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Kontak ditambahkan.")
		}
	}
	http.Redirect(w, r, "/admin/contacts", http.StatusSeeOther)
}

func (a *App) AdminContactDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	_ = a.Store.DeleteEmergencyContact(r.Context(), id)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "emergency_contacts", &id, "", "", a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "Kontak dihapus.")
	http.Redirect(w, r, "/admin/contacts", http.StatusSeeOther)
}

// ---------- Zones ----------

func (a *App) AdminZones(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListZones(r.Context(), false)
	d := a.base(r, "Zona Wilayah")
	d["Zones"] = list
	d["ActiveNav"] = "zones"
	d["Edit"] = &models.Zone{IsActive: true, Color: "#0d6efd", GeoJSON: `{"type":"Feature","properties":{},"geometry":{"type":"Polygon","coordinates":[[[116.95,-0.35],[117.05,-0.35],[117.05,-0.48],[116.95,-0.48],[116.95,-0.35]]]}}`}
	if id := atoi64(r.URL.Query().Get("edit")); id > 0 {
		if z, _ := a.Store.GetZone(r.Context(), id); z != nil {
			d["Edit"] = z
			d["IsEdit"] = true
		}
	}
	a.render(w, "page_admin_zones.html", d)
}

func (a *App) AdminZoneSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := atoi64(r.FormValue("id"))
	name := strings.TrimSpace(r.FormValue("name"))
	slug := strings.TrimSpace(r.FormValue("slug"))
	if slug == "" {
		slug = store.Slugify(name)
	} else {
		slug = store.Slugify(slug)
	}
	z := &models.Zone{
		ID:        id,
		Name:      name,
		Slug:      slug,
		Color:     strings.TrimSpace(r.FormValue("color")),
		GeoJSON:   strings.TrimSpace(r.FormValue("geojson")),
		IsActive:  r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on",
		SortOrder: int(atoi64(r.FormValue("sort_order"))),
	}
	if z.Color == "" {
		z.Color = "#0d6efd"
	}
	if z.Name == "" || z.GeoJSON == "" {
		a.Auth.SetFlash(r, "error", "Nama dan GeoJSON wajib.")
		http.Redirect(w, r, "/admin/zones", http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	if id > 0 {
		if err := a.Store.UpdateZone(r.Context(), z); err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "UPDATE", "zones", &id, "", z.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Zona diperbarui.")
			a.notifyMap("zone")
		}
	} else {
		newID, err := a.Store.CreateZone(r.Context(), z)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "CREATE", "zones", &newID, "", z.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Zona ditambahkan.")
			a.notifyMap("zone")
		}
	}
	http.Redirect(w, r, "/admin/zones", http.StatusSeeOther)
}

func (a *App) AdminZoneDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	_ = a.Store.DeleteZone(r.Context(), id)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "zones", &id, "", "", a.clientIP(r), r.UserAgent())
	a.notifyMap("zone_delete")
	a.Auth.SetFlash(r, "success", "Zona dihapus.")
	http.Redirect(w, r, "/admin/zones", http.StatusSeeOther)
}

// ---------- CMS pages ----------

func (a *App) AdminPages(w http.ResponseWriter, r *http.Request) {
	slug := r.URL.Query().Get("slug")
	if slug == "" {
		slug = "about"
	}
	page, _ := a.Store.GetSitePage(r.Context(), slug)
	if page == nil {
		title := slug
		if slug == "about" {
			title = "Tentang"
		} else if slug == "donasi" {
			title = "Donasi"
		}
		page = &models.SitePage{Slug: slug, Title: title}
	}
	pages, _ := a.Store.ListSitePages(r.Context())
	d := a.base(r, "Halaman CMS")
	d["PageDoc"] = page
	d["Pages"] = pages
	d["ActiveNav"] = "pages"
	a.render(w, "page_admin_pages.html", d)
}

func (a *App) AdminPageSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	slug := strings.TrimSpace(r.FormValue("slug"))
	title := strings.TrimSpace(r.FormValue("title"))
	body := r.FormValue("body_html")
	if slug != "about" && slug != "donasi" {
		a.Auth.SetFlash(r, "error", "Slug tidak diizinkan.")
		http.Redirect(w, r, "/admin/pages", http.StatusSeeOther)
		return
	}
	if title == "" {
		a.Auth.SetFlash(r, "error", "Judul wajib.")
		http.Redirect(w, r, "/admin/pages?slug="+slug, http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	_ = a.Store.UpsertSitePage(r.Context(), slug, title, body, &uid)
	a.Auth.SetFlash(r, "success", "Halaman disimpan.")
	http.Redirect(w, r, "/admin/pages?slug="+slug, http.StatusSeeOther)
}
