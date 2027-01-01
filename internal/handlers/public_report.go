package handlers

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/models"
	"civil-defense/internal/upload"
)

// LaporGet renders the citizen report form. The route is gated by RequireUser,
// so there is always a session here; the account name is used to prefill the
// reporter field and to attribute the submission.
func (a *App) LaporGet(w http.ResponseWriter, r *http.Request) {
	d := a.base(r, "Lapor Kejadian")
	d["Categories"] = activeCategories(r, a)
	d["ActiveNav"] = "lapor"
	d["Submitted"] = r.URL.Query().Get("ok") == "1"
	if d["Submitted"] == true {
		d["LastTicket"] = a.Auth.Sessions.GetInt64(r.Context(), "submitted_ticket")
		a.Auth.Sessions.Remove(r.Context(), "submitted_ticket")
	}
	d["Form"] = map[string]string{"reporter_name": a.Auth.Username(r)}
	if r.URL.Query().Get("ok") == "1" {
		d["FlashType"] = ""
		d["FlashMsg"] = ""
	}
	a.render(w, "page_lapor.html", d)
}

// LaporPost accepts a citizen submission, stores it as 'belum_diverifikasi'
// and leaves it out of the public map until an admin approves it.
func (a *App) LaporPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(upload.MaxSize + 1024*1024); err != nil {
		_ = r.ParseForm()
	}

	ip := a.clientIP(r)

	// Honeypot: real users never fill this hidden field.
	if strings.TrimSpace(r.FormValue("website")) != "" {
		a.Store.LogAudit(r.Context(), nil, "LAPOR_HONEYPOT", "reports", nil, ip, "", ip, r.UserAgent())
		http.Redirect(w, r, "/lapor?ok=1", http.StatusSeeOther)
		return
	}

	if a.Submit != nil {
		if ok, wait := a.Submit.Allowed(ip); !ok {
			mins := int(wait.Minutes()) + 1
			a.reRenderLapor(w, r, http.StatusTooManyRequests, map[string]string{
				"general": "Terlalu banyak laporan dari alamat ini. Coba lagi dalam " + strconv.Itoa(mins) + " menit.",
			}, nil)
			return
		}
	}

	title := strings.TrimSpace(r.FormValue("title"))
	catID := atoi64(r.FormValue("category_id"))
	desc := strings.TrimSpace(r.FormValue("description"))
	loc := strings.TrimSpace(r.FormValue("location_name"))
	latStr := strings.TrimSpace(r.FormValue("latitude"))
	lngStr := strings.TrimSpace(r.FormValue("longitude"))
	lat, latErr := strconv.ParseFloat(latStr, 64)
	lng, lngErr := strconv.ParseFloat(lngStr, 64)
	itime := fromDatetimeLocal(r.FormValue("incident_time"))
	radius, radiusOK := parseRadiusMiles(r)
	reporterName := strings.TrimSpace(r.FormValue("reporter_name"))
	reporterContact := strings.TrimSpace(r.FormValue("reporter_contact"))
	uid := a.Auth.UserID(r)
	if reporterName == "" {
		reporterName = a.Auth.Username(r)
	}

	errs := map[string]string{}
	if title == "" {
		errs["title"] = "Judul wajib diisi."
	} else if len([]rune(title)) > 160 {
		errs["title"] = "Judul maksimal 160 karakter."
	}
	if catID <= 0 {
		errs["category_id"] = "Pilih kategori."
	} else if cat, _ := a.Store.GetCategory(r.Context(), catID); cat == nil || !cat.IsActive {
		errs["category_id"] = "Kategori tidak valid."
	}
	if len([]rune(desc)) > 2000 {
		errs["description"] = "Deskripsi maksimal 2000 karakter."
	}
	if !radiusOK {
		errs["radius_miles"] = "Radius harus antara 1 dan 50 mil."
	}
	if latStr == "" || lngStr == "" {
		errs["location"] = "Tandai lokasi kejadian di peta."
	} else if latErr != nil || lngErr != nil ||
		math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) ||
		lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		errs["location"] = "Koordinat tidak valid."
	}
	if len([]rune(reporterName)) > 100 {
		errs["reporter_name"] = "Nama maksimal 100 karakter."
	}
	if len([]rune(reporterContact)) > 100 {
		errs["reporter_contact"] = "Kontak maksimal 100 karakter."
	}
	if len(errs) > 0 {
		// Validation mistakes are not counted: only stored submissions are the
		// spam vector worth throttling.
		a.reRenderLapor(w, r, http.StatusBadRequest, errs, map[string]string{
			"title": title, "description": desc, "location_name": loc,
			"latitude": latStr, "longitude": lngStr,
			"incident_time": r.FormValue("incident_time"),
			"reporter_name": reporterName, "reporter_contact": reporterContact,
			"category_id": strconv.FormatInt(catID, 10),
			"radius_miles": strings.TrimSpace(r.FormValue("radius_miles")),
		})
		return
	}

	// Prefer a polygon match. Only accept active, known fallback regions.
	region := a.Store.ResolveRegionName(r.Context(), lat, lng)
	if region == "" {
		manual := strings.TrimSpace(r.FormValue("region"))
		if manual != "" {
			regions, _ := a.Store.ListRegions(r.Context(), true)
			for _, candidate := range regions {
				if candidate.Name == manual {
					region = manual
					break
				}
			}
		}
	}

	var photoPath string
	if f, hdr, err := r.FormFile("photo"); err == nil {
		_ = f.Close()
		path, err := upload.SaveImage(hdr, a.Cfg.UploadDir)
		if err != nil {
			a.reRenderLapor(w, r, http.StatusBadRequest, map[string]string{"photo": err.Error()}, map[string]string{
				"title": title, "description": desc, "location_name": loc,
				"latitude": latStr, "longitude": lngStr,
				"incident_time": r.FormValue("incident_time"),
				"reporter_name": reporterName, "reporter_contact": reporterContact,
				"category_id": strconv.FormatInt(catID, 10),
			})
			return
		}
		photoPath = path
	}

	if itime == "" {
		itime = time.Now().Format("2006-01-02 15:04:05")
	}

	rep := &models.Report{
		Title: title, CategoryID: catID, Description: desc, LocationName: loc,
		Latitude: &lat, Longitude: &lng, Region: region, IncidentTime: itime,
		Source: "Warga", PhotoPath: photoPath,
		Status:          "belum_diverifikasi",
		RadiusMiles:     radius,
		ReporterName:    reporterName,
		ReporterContact: reporterContact,
		CreatedBy:       &uid,
	}
	newID, err := a.Store.CreateReport(r.Context(), rep)
	if err != nil {
		if photoPath != "" {
			upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
		}
		a.reRenderLapor(w, r, http.StatusInternalServerError,
			map[string]string{"general": "Gagal menyimpan laporan. Coba lagi."}, nil)
		return
	}

	if a.Submit != nil {
		a.Submit.Fail(ip) // throttle on stored submissions, not on typos
	}
	a.Store.LogAudit(r.Context(), &uid, "CREATE_PUBLIC", "reports", &newID, "", title, ip, r.UserAgent())
	a.Auth.Sessions.Put(r.Context(), "submitted_ticket", newID)
	// Deliberately no notifyMap: a pending report is not public yet.
	http.Redirect(w, r, "/lapor?ok=1", http.StatusSeeOther)
}

// reRenderLapor shows the form again with errors and the submitted values.
func (a *App) reRenderLapor(w http.ResponseWriter, r *http.Request, code int, errs, form map[string]string) {
	d := a.base(r, "Lapor Kejadian")
	d["Categories"] = activeCategories(r, a)
	d["ActiveNav"] = "lapor"
	d["Errors"] = errs
	if form == nil {
		form = map[string]string{}
	}
	form["region"] = r.FormValue("region")
	d["Form"] = form
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	a.render(w, "page_lapor.html", d)
}

// activeCategories lists categories selectable on the public form.
func activeCategories(r *http.Request, a *App) []models.Category {
	list, _ := a.Store.ListCategories(r.Context(), true)
	return list
}

// ---------- Admin moderation ----------

// AdminReportApprove publishes a pending citizen report.
func (a *App) AdminReportApprove(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	rep, _ := a.Store.GetReport(r.Context(), id)
	if rep == nil {
		a.Auth.SetFlash(r, "error", "Laporan tidak ditemukan.")
		http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
		return
	}
	_ = r.ParseForm()
	note := strings.TrimSpace(r.FormValue("moderation_note"))
	previous := rep.Status
	if rep.Revision != atoi64(r.FormValue("revision")) || a.Store.ApproveReport(r.Context(), rep, note) != nil {
		a.Auth.SetFlash(r, "error", "Gagal menyetujui. Muat ulang dan periksa status laporan.")
		http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "APPROVE", "reports", &id, previous, rep.Status, a.clientIP(r), r.UserAgent())
	a.notifyMap("report_approve")
	if rep.Status == "selesai" {
		a.Auth.SetFlash(r, "success", "Laporan disetujui dan diarsipkan karena masa berlaku telah habis.")
	} else {
		a.BroadcastReport(rep)
		a.Auth.SetFlash(r, "success", "Laporan disetujui.")
	}
	http.Redirect(w, r, "/admin/reports?status=belum_diverifikasi", http.StatusSeeOther)
}

// AdminReportReject discards a pending citizen report (and its photo).
func (a *App) AdminReportReject(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	rep, _ := a.Store.GetReport(r.Context(), id)
	if rep == nil {
		a.Auth.SetFlash(r, "error", "Laporan tidak ditemukan.")
		http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
		return
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	if reason == "" {
		reason = "Informasi belum dapat diverifikasi. Silakan kirim ulang dengan rincian yang lengkap."
	}
	if len([]rune(reason)) > 500 || rep.Revision != atoi64(r.FormValue("revision")) ||
		a.Store.RejectReport(r.Context(), id, rep.Revision, reason) != nil {
		a.Auth.SetFlash(r, "error", "Gagal menolak. Muat ulang dan periksa status laporan.")
		http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
		return
	}
	if rep.PhotoPath != "" {
		upload.DeleteIfExists(a.Cfg.UploadDir, rep.PhotoPath)
	}
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "REJECT", "reports", &id, rep.Title, "", a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "Laporan ditolak. Alasan tersimpan untuk pelapor.")
	http.Redirect(w, r, "/admin/reports?status=belum_diverifikasi", http.StatusSeeOther)
}
