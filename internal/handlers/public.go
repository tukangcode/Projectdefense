package handlers

import (
	"html/template"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/web"
)

func (a *App) ReportDetail(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	rep, err := a.Store.GetPublicReport(r.Context(), id)
	if err != nil || rep == nil {
		a.Auth.SetFlash(r, "error", "Laporan tidak ditemukan.")
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	d := a.base(r, rep.Title)
	d["Report"] = rep
	d["Events"], err = a.Store.Timeline(r.Context(), id, false)
	if err != nil {
		http.Error(w, "Riwayat tidak tersedia.", 500)
		return
	}
	a.render(w, "page_report.html", d)
}

func (a *App) Facilities(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListFacilities(r.Context())
	d := a.base(r, "Fasilitas")
	d["Facilities"] = list
	a.render(w, "page_facilities.html", d)
}

func (a *App) FacilityDetail(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	f, err := a.Store.GetFacility(r.Context(), id)
	if err != nil || f == nil || !f.IsActive {
		a.Auth.SetFlash(r, "error", "Fasilitas tidak ditemukan.")
		http.Redirect(w, r, "/facilities", http.StatusSeeOther)
		return
	}
	d := a.base(r, f.Name)
	d["Facility"] = f
	a.render(w, "page_facility.html", d)
}

func (a *App) Emergency(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListEmergencyContacts(r.Context())
	d := a.base(r, "Kontak Darurat")
	d["Contacts"] = list
	a.render(w, "page_emergency.html", d)
}

func (a *App) About(w http.ResponseWriter, r *http.Request) {
	cats, _ := a.Store.ListCategories(r.Context(), true)
	page, _ := a.Store.GetSitePage(r.Context(), "about")
	d := a.base(r, "Tentang")
	if page != nil && page.Title != "" {
		d["Title"] = page.Title
	}
	d["Categories"] = cats
	d["PageDoc"] = page
	if page != nil {
		d["BodyHTML"] = template.HTML(web.SanitizeRichHTML(page.BodyHTML))
	}
	a.render(w, "page_about.html", d)
}

func (a *App) Donasi(w http.ResponseWriter, r *http.Request) {
	page, _ := a.Store.GetSitePage(r.Context(), "donasi")
	d := a.base(r, "Donasi")
	if page != nil && page.Title != "" {
		d["Title"] = page.Title
	}
	d["PageDoc"] = page
	if page != nil {
		d["BodyHTML"] = template.HTML(web.SanitizeRichHTML(page.BodyHTML))
	}
	a.render(w, "page_donasi.html", d)
}
