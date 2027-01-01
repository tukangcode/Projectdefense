package handlers

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/auth"
	"civil-defense/internal/models"
	"civil-defense/internal/store"
	"civil-defense/internal/upload"
)

func (a *App) AdminReports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := int(atoi64(q.Get("page")))
	if page < 1 {
		page = 1
	}
	limit := 20
	offset := (page - 1) * limit
	status := q.Get("status")
	region := q.Get("region")
	catID := atoi64(q.Get("category"))
	search := strings.TrimSpace(q.Get("search"))
	list, total, _ := a.Store.ListReportsAdmin(r.Context(), status, region, catID, search, limit, offset)
	cats, _ := a.Store.ListCategories(r.Context(), true)
	pages := (total + limit - 1) / limit
	d := a.base(r, "Kelola Laporan")
	d["Reports"] = list
	d["Conversations"], _ = a.Store.ConversationStates(r.Context(), list)
	d["Categories"] = cats
	d["Total"] = total
	d["Page"] = page
	d["Pages"] = pages
	d["FilterStatus"] = status
	d["FilterRegion"] = region
	d["FilterCategory"] = catID
	d["FilterSearch"] = search
	d["ActiveNav"] = "reports"
	a.render(w, "page_admin_reports.html", d)
}

func (a *App) AdminReportForm(w http.ResponseWriter, r *http.Request) {
	cats, _ := a.Store.ListCategories(r.Context(), true)
	zones, _ := a.Store.ListZones(r.Context(), true)
	d := a.base(r, "Tambah Laporan")
	d["Categories"] = cats
	d["Zones"] = zones
	d["ActiveNav"] = "reports"
	d["IsEdit"] = false
	d["SelectedZoneID"] = int64(0)
	d["ReferenceLinkFields"] = make([]string, 3)
	d["ImageLinkFields"] = make([]string, 3)
	id := atoi64(chi.URLParam(r, "id"))
	if id > 0 {
		rep, err := a.Store.GetReport(r.Context(), id)
		if err != nil || rep == nil {
			a.Auth.SetFlash(r, "error", "Laporan tidak ditemukan.")
			http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
			return
		}
		rep.IncidentTime = toDatetimeLocal(rep.IncidentTime)
		if rep.ExpiresAt != "" {
			rep.ExpiresAt = toDatetimeLocal(rep.ExpiresAt)
		}
		if rep.ZoneID != nil {
			d["SelectedZoneID"] = *rep.ZoneID
		}
		d["Title"] = "Edit Laporan"
		d["IsEdit"] = true
		d["Report"] = rep
		d["Events"], err = a.Store.Timeline(r.Context(), id, true)
		if err != nil {
			http.Error(w, "Riwayat tidak tersedia.", 500)
			return
		}
		d["ReferenceLinkFields"] = linkFormValues(rep.ReferenceLinks, 3)
		d["ImageLinkFields"] = linkFormValues(rep.ImageLinks, 3)
	} else {
		d["Report"] = &models.Report{
			Status:       "belum_diverifikasi",
			Latitude:     floatPtr(-0.4029),
			Longitude:    floatPtr(116.9909),
			IncidentTime: "",
		}
	}
	a.render(w, "page_admin_report_form.html", d)
}

func floatPtr(f float64) *float64 { return &f }

// decodeLinkList reads the JSON string-array columns used for report sources.
// Invalid or legacy values behave as an empty list rather than breaking the form.
func decodeLinkList(raw string) []string {
	var links []string
	if json.Unmarshal([]byte(raw), &links) != nil {
		return []string{}
	}
	out := make([]string, 0, len(links))
	for _, link := range links {
		if link = strings.TrimSpace(link); link != "" {
			out = append(out, link)
		}
	}
	return out
}

func linkFormValues(raw string, count int) []string {
	links := decodeLinkList(raw)
	for len(links) < count {
		links = append(links, "")
	}
	if len(links) > count {
		links = links[:count]
	}
	return links
}

func formLinkValues(r *http.Request, prefix string, count int) []string {
	links := []string{}
	for i := 1; i <= count; i++ {
		if v := strings.TrimSpace(r.FormValue(fmt.Sprintf("%s_%d", prefix, i))); v != "" {
			links = append(links, v)
		}
	}
	return links
}

func hasFormLinkFields(r *http.Request, prefix string) bool {
	for key := range r.Form {
		if strings.HasPrefix(key, prefix+"_") {
			return true
		}
	}
	return false
}

func toDatetimeLocal(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, " ", "T")
	if len(s) >= 16 {
		return s[:16]
	}
	return s
}

func fromDatetimeLocal(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "T", " ")
	if len(s) == 16 {
		s += ":00"
	}
	return s
}

func (a *App) AdminReportSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(upload.MaxSize + 1024*1024); err != nil {
		_ = r.ParseForm()
	}
	id := atoi64(chi.URLParam(r, "id"))
	isEdit := id > 0

	title := strings.TrimSpace(r.FormValue("title"))
	catID := atoi64(r.FormValue("category_id"))
	desc := strings.TrimSpace(r.FormValue("description"))
	loc := strings.TrimSpace(r.FormValue("location_name"))
	region := r.FormValue("region")
	latStr := strings.TrimSpace(r.FormValue("latitude"))
	lngStr := strings.TrimSpace(r.FormValue("longitude"))
	lat, latErr := strconv.ParseFloat(latStr, 64)
	lng, lngErr := strconv.ParseFloat(lngStr, 64)
	validCoords := latErr == nil && lngErr == nil &&
		!math.IsNaN(lat) && !math.IsInf(lat, 0) &&
		!math.IsNaN(lng) && !math.IsInf(lng, 0) &&
		lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
	itime := fromDatetimeLocal(r.FormValue("incident_time"))
	source := strings.TrimSpace(r.FormValue("source"))
	status := r.FormValue("status")
	if !models.ValidStatus(status) {
		status = "belum_diverifikasi"
	}
	zoneID := atoi64(r.FormValue("zone_id"))
	expiresManual := fromDatetimeLocal(r.FormValue("expires_at"))
	radius, radiusOK := parseRadiusMiles(r)

	// Wilayah: explicit dropdown wins; "auto_region" resolves from the pin.
	regionNames := a.Store.ListRegionNames(r.Context())
	hasPin := latStr != "" && lngStr != "" && validCoords
	if hasPin && (r.FormValue("auto_region") == "1" || r.FormValue("auto_region") == "on") {
		if resolved := a.Store.ResolveRegionName(r.Context(), lat, lng); resolved != "" {
			region = resolved
		}
	}
	if region == "" && hasPin {
		region = a.Store.ResolveRegionName(r.Context(), lat, lng)
	}

	var errs []string
	if title == "" || len(title) > 255 {
		errs = append(errs, "Judul wajib diisi.")
	}
	if catID <= 0 {
		errs = append(errs, "Kategori wajib.")
	}
	if !validRegionName(region, regionNames) {
		errs = append(errs, "Wilayah tidak valid.")
	}
	if latStr == "" || lngStr == "" || !validCoords {
		errs = append(errs, "Koordinat tidak valid.")
	}
	if itime == "" {
		errs = append(errs, "Waktu kejadian wajib.")
	}
	if !radiusOK {
		errs = append(errs, "Radius harus antara 1 dan 50 mil.")
	}

	var old *models.Report
	if isEdit {
		old, _ = a.Store.GetReport(r.Context(), id)
		if old == nil || old.Revision != atoi64(r.FormValue("revision")) {
			a.Auth.SetFlash(r, "error", "Laporan berubah atau sudah dihapus. Muat ulang halaman.")
			http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
			return
		}
	}

	refs := formLinkValues(r, "reference_link", 3)
	imgs := formLinkValues(r, "image_link", 3)
	// A missing field set means an older/custom client did not submit media
	// metadata. Preserve it; explicit empty rendered fields still clear values.
	if old != nil && !hasFormLinkFields(r, "reference_link") {
		refs = decodeLinkList(old.ReferenceLinks)
	}
	if old != nil && !hasFormLinkFields(r, "image_link") {
		imgs = decodeLinkList(old.ImageLinks)
	}
	refJSON, _ := json.Marshal(refs)
	imgJSON, _ := json.Marshal(imgs)

	if len(errs) > 0 {
		a.Auth.SetFlash(r, "error", strings.Join(errs, " "))
		if isEdit {
			http.Redirect(w, r, "/admin/reports/"+strconv.FormatInt(id, 10)+"/edit", http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/admin/reports/new", http.StatusSeeOther)
		}
		return
	}

	var photoPath string
	uid := a.Auth.UserID(r)
	if old != nil {
		photoPath = old.PhotoPath
	}

	if f, hdr, err := r.FormFile("photo"); err == nil {
		_ = f.Close()
		path, err := upload.SaveImage(hdr, a.Cfg.UploadDir)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
			http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
			return
		}
		if path != "" {
			photoPath = path
		}
	}
	if r.FormValue("remove_photo") == "1" && photoPath != "" {
		if old == nil || photoPath != old.PhotoPath {
			upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
		}
		photoPath = ""
	}

	// TTL / expires
	expiresAt := expiresManual
	if expiresAt == "" && (status == "diverifikasi" || status == "berlangsung") {
		if cat, _ := a.Store.GetCategory(r.Context(), catID); cat != nil {
			expiresAt = store.ComputeExpiresAt(itime, cat.DefaultTTLHours)
		}
	}
	if status == "selesai" {
		expiresAt = ""
	}

	// Zone: manual or auto point-in-polygon
	var zPtr *int64
	if zoneID > 0 {
		zPtr = &zoneID
	} else if resolved := a.Store.ResolveZoneID(r.Context(), lat, lng); resolved != nil {
		zPtr = resolved
	}

	rep := &models.Report{
		ID: id, Title: title, CategoryID: catID, Description: desc, LocationName: loc,
		Latitude: &lat, Longitude: &lng, Region: region, IncidentTime: itime, Source: source,
		PhotoPath: photoPath, ReferenceLinks: string(refJSON), ImageLinks: string(imgJSON),
		Status: status, ExpiresAt: expiresAt, RadiusMiles: radius, ZoneID: zPtr, CreatedBy: &uid,
	}
	if old != nil {
		rep.Priority = old.Priority
	}
	if raw := r.FormValue("priority"); raw != "" {
		if raw == "1" || raw == "2" {
			rep.Priority = int(atoi64(raw))
		} else {
			rep.Priority = 0
		}
	}
	// Citizen metadata is not editable from the admin form — keep what's stored.
	if old != nil {
		rep.Revision = old.Revision
		rep.ReporterName = old.ReporterName
		rep.ReporterContact = old.ReporterContact
		rep.ModerationNote = old.ModerationNote
	}

	ip := a.clientIP(r)
	ua := r.UserAgent()
	if isEdit {
		if err := a.Store.UpdateReport(r.Context(), rep); err != nil {
			if photoPath != "" && photoPath != old.PhotoPath {
				upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
			}
			a.Auth.SetFlash(r, "error", "Gagal memperbarui laporan. Muat ulang dan periksa statusnya.")
			http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
			return
		}
		if old.PhotoPath != "" && old.PhotoPath != photoPath {
			upload.DeleteIfExists(a.Cfg.UploadDir, old.PhotoPath)
		}
		a.Store.LogAudit(r.Context(), &uid, "UPDATE", "reports", &id, "", title, ip, ua)
		a.Auth.SetFlash(r, "success", "Laporan diperbarui.")
	} else {
		newID, err := a.Store.CreateReport(r.Context(), rep)
		if err != nil {
			if photoPath != "" {
				upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
			}
			a.Auth.SetFlash(r, "error", "Gagal simpan: "+err.Error())
			http.Redirect(w, r, "/admin/reports/new", http.StatusSeeOther)
			return
		}
		a.Store.LogAudit(r.Context(), &uid, "CREATE", "reports", &newID, "", title, ip, ua)
		a.Auth.SetFlash(r, "success", "Laporan ditambahkan.")
		if status == "diverifikasi" || status == "berlangsung" {
			if saved, _ := a.Store.GetReport(r.Context(), newID); saved != nil {
				a.BroadcastReport(saved)
			}
		}
	}
	a.notifyMap("report")
	http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
}

func (a *App) AdminReportDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	old, _ := a.Store.GetReport(r.Context(), id)
	if old == nil || old.Revision != atoi64(r.FormValue("revision")) {
		a.Auth.SetFlash(r, "error", "Tidak ditemukan.")
		http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
		return
	}
	if a.Store.DeleteReport(r.Context(), id, old.Revision) != nil {
		a.Auth.SetFlash(r, "error", "Gagal menghapus laporan. Muat ulang halaman.")
		http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
		return
	}
	if old.PhotoPath != "" {
		upload.DeleteIfExists(a.Cfg.UploadDir, old.PhotoPath)
	}
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "reports", &id, old.Title, "", a.clientIP(r), r.UserAgent())
	a.notifyMap("report_delete")
	a.Auth.SetFlash(r, "success", "Laporan dihapus.")
	http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
}

func (a *App) AdminFacilities(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := int(atoi64(q.Get("page")))
	if page < 1 {
		page = 1
	}
	limit := 20
	offset := (page - 1) * limit
	ftype := q.Get("type")
	region := q.Get("region")
	search := strings.TrimSpace(q.Get("search"))
	list, total, _ := a.Store.ListFacilitiesPaged(r.Context(), ftype, region, search, limit, offset)
	pages := (total + limit - 1) / limit
	d := a.base(r, "Kelola Fasilitas")
	d["Facilities"] = list
	d["Total"] = total
	d["Page"] = page
	d["Pages"] = pages
	d["FilterType"] = ftype
	d["FilterRegion"] = region
	d["FilterSearch"] = search
	d["ActiveNav"] = "facilities"
	a.render(w, "page_admin_facilities.html", d)
}

func (a *App) AdminFacilityForm(w http.ResponseWriter, r *http.Request) {
	d := a.base(r, "Tambah Fasilitas")
	d["ActiveNav"] = "facilities"
	d["IsEdit"] = false
	id := atoi64(chi.URLParam(r, "id"))
	if id > 0 {
		f, err := a.Store.GetFacility(r.Context(), id)
		if err != nil || f == nil {
			a.Auth.SetFlash(r, "error", "Fasilitas tidak ditemukan.")
			http.Redirect(w, r, "/admin/facilities", http.StatusSeeOther)
			return
		}
		d["Title"] = "Edit Fasilitas"
		d["IsEdit"] = true
		d["Facility"] = f
	} else {
		d["Facility"] = &models.Facility{Latitude: -0.4029, Longitude: 116.9909, IsActive: true, Icon: "geo-alt"}
	}
	a.render(w, "page_admin_facility_form.html", d)
}

func (a *App) AdminFacilitySave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(upload.MaxSize + 1024*1024); err != nil {
		_ = r.ParseForm()
	}
	id := atoi64(chi.URLParam(r, "id"))
	name := strings.TrimSpace(r.FormValue("name"))
	ftype := r.FormValue("type")
	region := r.FormValue("region")
	address := strings.TrimSpace(r.FormValue("address"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	desc := strings.TrimSpace(r.FormValue("description"))
	icon := strings.TrimSpace(r.FormValue("icon"))
	if icon == "" {
		icon = "geo-alt"
	}
	latStr := strings.TrimSpace(r.FormValue("latitude"))
	lngStr := strings.TrimSpace(r.FormValue("longitude"))
	lat, latErr := strconv.ParseFloat(latStr, 64)
	lng, lngErr := strconv.ParseFloat(lngStr, 64)
	validCoords := latErr == nil && lngErr == nil &&
		!math.IsNaN(lat) && !math.IsInf(lat, 0) &&
		!math.IsNaN(lng) && !math.IsInf(lng, 0) &&
		lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
	active := r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on"

	// Wilayah: dropdown wins; auto_region resolves from the pin.
	regionNames := a.Store.ListRegionNames(r.Context())
	hasPin := latStr != "" && lngStr != "" && validCoords
	if hasPin && (r.FormValue("auto_region") == "1" || r.FormValue("auto_region") == "on") {
		if resolved := a.Store.ResolveRegionName(r.Context(), lat, lng); resolved != "" {
			region = resolved
		}
	}
	if region == "" && hasPin {
		region = a.Store.ResolveRegionName(r.Context(), lat, lng)
	}

	if name == "" || !models.ValidFacilityType(ftype) || !validRegionName(region, regionNames) || !hasPin {
		a.Auth.SetFlash(r, "error", "Data fasilitas tidak valid.")
		http.Redirect(w, r, "/admin/facilities", http.StatusSeeOther)
		return
	}

	photoPath := ""
	if id > 0 {
		if old, _ := a.Store.GetFacility(r.Context(), id); old != nil {
			photoPath = old.PhotoPath
		}
	}
	if f, hdr, err := r.FormFile("photo"); err == nil {
		_ = f.Close()
		path, err := upload.SaveImage(hdr, a.Cfg.UploadDir)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
			http.Redirect(w, r, "/admin/facilities", http.StatusSeeOther)
			return
		}
		if path != "" {
			if photoPath != "" {
				upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
			}
			photoPath = path
		}
	}
	if r.FormValue("remove_photo") == "1" && photoPath != "" {
		upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
		photoPath = ""
	}

	f := &models.Facility{
		ID: id, Name: name, Type: ftype, Region: region, Latitude: lat, Longitude: lng,
		Phone: phone, Address: address, Description: desc, Icon: icon, PhotoPath: photoPath, IsActive: active,
	}
	uid := a.Auth.UserID(r)
	if id > 0 {
		_ = a.Store.UpdateFacility(r.Context(), f)
		a.Store.LogAudit(r.Context(), &uid, "UPDATE", "facilities", &id, "", name, a.clientIP(r), r.UserAgent())
		a.Auth.SetFlash(r, "success", "Fasilitas diperbarui.")
	} else {
		newID, err := a.Store.CreateFacility(r.Context(), f)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "CREATE", "facilities", &newID, "", name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Fasilitas ditambahkan.")
		}
	}
	a.notifyMap("facility")
	http.Redirect(w, r, "/admin/facilities", http.StatusSeeOther)
}

func (a *App) AdminFacilityDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	if old, _ := a.Store.GetFacility(r.Context(), id); old != nil && old.PhotoPath != "" {
		upload.DeleteIfExists(a.Cfg.UploadDir, old.PhotoPath)
	}
	_ = a.Store.DeleteFacility(r.Context(), id)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "facilities", &id, "", "", a.clientIP(r), r.UserAgent())
	a.notifyMap("facility_delete")
	a.Auth.SetFlash(r, "success", "Fasilitas dihapus.")
	http.Redirect(w, r, "/admin/facilities", http.StatusSeeOther)
}

func (a *App) AdminUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := int(atoi64(q.Get("page")))
	if page < 1 {
		page = 1
	}
	limit := 20
	offset := (page - 1) * limit
	search := strings.TrimSpace(q.Get("search"))
	role := q.Get("role")
	if role != "" && !models.ValidRole(role) {
		role = ""
	}
	list, total, _ := a.Store.ListUsersPaged(r.Context(), search, role, limit, offset)
	counts, _ := a.Store.UserRoleCounts(r.Context())
	pages := (total + limit - 1) / limit
	d := a.base(r, "Kelola Pengguna")
	d["Users"] = list
	d["Total"] = total
	d["Page"] = page
	d["Pages"] = pages
	d["FilterSearch"] = search
	d["FilterRole"] = role
	d["RoleCounts"] = counts
	d["AuthUserID"] = a.Auth.UserID(r)
	d["Roles"] = models.Roles
	d["RoleLabels"] = models.RoleLabels
	d["RegistrationOpen"] = a.registrationEnabled(r.Context())
	d["ActiveNav"] = "users"
	a.render(w, "page_admin_users.html", d)
}

func (a *App) AdminUserCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	username := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	password := r.FormValue("password")
	role := r.FormValue("role")
	// Dashboard-created accounts may be any known role (registration is closed,
	// so this is also where citizens come from). An unknown value falls back to
	// admin rather than being stored raw.
	if !models.ValidRole(role) {
		role = models.RoleAdmin
	}
	active := r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on"
	if len(username) < 3 || len(password) < 8 || len(password) > 72 || fullName == "" || email == "" {
		a.Auth.SetFlash(r, "error", "Data user tidak valid (password 8–72 karakter).")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	taken, _ := a.Store.UsernameOrEmailTaken(r.Context(), username, email)
	if taken {
		a.Auth.SetFlash(r, "error", "Username/email sudah dipakai.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		a.Auth.SetFlash(r, "error", "Hash gagal.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	id, err := a.Store.CreateUser(r.Context(), username, email, hash, fullName, role, active)
	if err != nil {
		a.Auth.SetFlash(r, "error", err.Error())
	} else {
		uid := a.Auth.UserID(r)
		a.Store.LogAudit(r.Context(), &uid, "CREATE_USER", "users", &id, "", username, a.clientIP(r), r.UserAgent())
		a.Auth.SetFlash(r, "success", "User ditambahkan.")
	}
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func (a *App) AdminUserToggle(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	if id == a.Auth.UserID(r) {
		a.Auth.SetFlash(r, "error", "Tidak bisa suspend akun sendiri.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	u, _ := a.Store.GetUserByID(r.Context(), id)
	if u == nil {
		a.Auth.SetFlash(r, "error", "User tidak ditemukan.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	if u.IsActive && u.Role == "superadmin" {
		n, _ := a.Store.CountSuperadmins(r.Context())
		if n <= 1 {
			a.Auth.SetFlash(r, "error", "Tidak bisa suspend superadmin terakhir.")
			http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
			return
		}
	}
	_ = a.Store.SetUserActive(r.Context(), id, !u.IsActive)
	uid := a.Auth.UserID(r)
	action := "SUSPEND_USER"
	msg := "User disuspend."
	if !u.IsActive {
		action = "ACTIVATE_USER"
		msg = "User diaktifkan."
	}
	a.Store.LogAudit(r.Context(), &uid, action, "users", &id, "", u.Username, a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", msg)
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func (a *App) AdminUserUpdate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := atoi64(chi.URLParam(r, "id"))
	u, _ := a.Store.GetUserByID(r.Context(), id)
	if u == nil {
		a.Auth.SetFlash(r, "error", "User tidak ditemukan.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	role := r.FormValue("role")
	// An unknown value keeps the existing role instead of silently promoting
	// the account to admin. Citizens are editable here too, so 'warga' is valid.
	if !models.ValidRole(role) {
		role = u.Role
	}
	active := r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on"
	if id == a.Auth.UserID(r) {
		active = true // cannot suspend self via edit
	}
	pass := r.FormValue("password")
	if pass != "" && (len(pass) < 8 || len(pass) > 72) {
		a.Auth.SetFlash(r, "error", "Password baru harus 8–72 karakter.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	var hashPtr *string
	if len(pass) >= 8 {
		h, err := auth.HashPassword(pass)
		if err == nil {
			hashPtr = &h
		}
	}
	if fullName == "" {
		a.Auth.SetFlash(r, "error", "Nama wajib diisi.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	if email == "" && models.IsStaffRole(role) {
		a.Auth.SetFlash(r, "error", "Email wajib untuk akun petugas.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	if email != "" {
		taken, _ := a.Store.EmailTaken(r.Context(), email, id)
		if taken {
			a.Auth.SetFlash(r, "error", "Email sudah dipakai.")
			http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
			return
		}
	}
	// Suspending and deleting already refuse to remove the last active
	// superadmin. Editing must too: changing that account's role, or clearing
	// its active flag, would leave user management with no one who can reach it.
	if u.IsActive && u.Role == models.RoleSuperadmin && (role != models.RoleSuperadmin || !active) {
		n, _ := a.Store.CountSuperadmins(r.Context())
		if n <= 1 {
			a.Auth.SetFlash(r, "error", "Tidak bisa mengubah superadmin terakhir.")
			http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
			return
		}
	}
	_ = a.Store.UpdateUser(r.Context(), id, email, fullName, role, active, hashPtr)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "UPDATE_USER", "users", &id, "", u.Username, a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "User diperbarui.")
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func (a *App) AdminUserDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	if id == a.Auth.UserID(r) {
		a.Auth.SetFlash(r, "error", "Tidak bisa hapus akun sendiri.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	u, _ := a.Store.GetUserByID(r.Context(), id)
	if u != nil && u.Role == "superadmin" {
		n, _ := a.Store.CountSuperadmins(r.Context())
		if n <= 1 {
			a.Auth.SetFlash(r, "error", "Tidak bisa hapus superadmin terakhir.")
			http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
			return
		}
	}
	_ = a.Store.DeleteUser(r.Context(), id)
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE_USER", "users", &id, "", "", a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "User dihapus.")
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func (a *App) AdminSettingsGet(w http.ResponseWriter, r *http.Request) {
	user, _ := a.Store.GetUserByID(r.Context(), a.Auth.UserID(r))
	cats, _ := a.Store.ListCategories(r.Context(), false)
	d := a.base(r, "Pengaturan")
	d["User"] = user
	d["Categories"] = cats
	d["SiteName"] = a.siteName(r.Context())
	d["ActiveNav"] = "settings"
	a.render(w, "page_admin_settings.html", d)
}

func (a *App) AdminSettingsPost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	uid := a.Auth.UserID(r)
	action := r.FormValue("action")
	switch action {
	case "profile":
		fullName := strings.TrimSpace(r.FormValue("full_name"))
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		if fullName == "" || email == "" {
			a.Auth.SetFlash(r, "error", "Nama/email wajib.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		taken, _ := a.Store.EmailTaken(r.Context(), email, uid)
		if taken {
			a.Auth.SetFlash(r, "error", "Email sudah dipakai.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		_ = a.Store.UpdateProfile(r.Context(), uid, fullName, email)
		a.Auth.SetFlash(r, "success", "Profil diperbarui.")
	case "password":
		cur := r.FormValue("current_password")
		neu := r.FormValue("new_password")
		conf := r.FormValue("confirm_password")
		u, _ := a.Store.GetUserByID(r.Context(), uid)
		if u == nil || !auth.CheckPassword(u.PasswordHash, cur) {
			a.Auth.SetFlash(r, "error", "Password lama salah.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		if len(neu) < 8 || len(neu) > 72 || neu != conf {
			a.Auth.SetFlash(r, "error", "Password baru harus 8–72 karakter dan cocok dengan konfirmasi.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		hash, err := auth.HashPassword(neu)
		if err != nil {
			a.Auth.SetFlash(r, "error", "Gagal memproses password baru.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		if err := a.Store.UpdatePassword(r.Context(), uid, hash); err != nil {
			a.Auth.SetFlash(r, "error", "Gagal menyimpan password baru.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		a.Auth.SetFlash(r, "success", "Password diganti.")
	case "site_name":
		name := strings.TrimSpace(r.FormValue("site_name"))
		if name == "" || len(name) > 60 {
			a.Auth.SetFlash(r, "error", "Nama situs wajib diisi (maksimal 60 karakter).")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		old := a.siteName(r.Context())
		if err := a.Store.SetSetting(r.Context(), SettingSiteName, name); err != nil {
			a.Auth.SetFlash(r, "error", "Gagal menyimpan nama situs.")
			http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
			return
		}
		a.Store.LogAudit(r.Context(), &uid, "SITE_NAME_CHANGE", "settings", nil, old, name, a.clientIP(r), r.UserAgent())
		a.Auth.SetFlash(r, "success", "Nama situs diperbarui menjadi \""+name+"\".")
	case "category_ttl":
		catID := atoi64(r.FormValue("category_id"))
		ttlStr := strings.TrimSpace(r.FormValue("default_ttl_hours"))
		var ttl *int
		if ttlStr != "" {
			n, err := strconv.Atoi(ttlStr)
			if err == nil && n > 0 {
				ttl = &n
			}
		}
		_ = a.Store.UpdateCategoryTTL(r.Context(), catID, ttl)
		a.Auth.SetFlash(r, "success", "TTL kategori disimpan.")
	}
	http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
}
