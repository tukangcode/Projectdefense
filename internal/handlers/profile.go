package handlers

import (
	"context"
	"net/http"
	"strings"

	"civil-defense/internal/models"
	"civil-defense/internal/upload"
)

// ---------- registration toggle (Kelola Pengguna) ----------

// SettingRegistrationOpen persists the /daftar gate. Absent means open —
// the ceremony (Latin passphrase) is always on regardless.
const SettingRegistrationOpen = "registration_open"

func (a *App) registrationEnabled(ctx context.Context) bool {
	return a.Store.GetSetting(ctx, SettingRegistrationOpen) != "0"
}

// AdminRegistrationToggle flips the public /daftar gate. Superadmin-only:
// closing registration is a policy decision, same as user management.
func (a *App) AdminRegistrationToggle(w http.ResponseWriter, r *http.Request) {
	current := a.registrationEnabled(r.Context())
	next := "0"
	msg := "Pendaftaran mandiri ditutup."
	if !current {
		next = "1"
		msg = "Pendaftaran mandiri dibuka (dengan kalimat kunci Latin)."
	}
	if err := a.Store.SetSetting(r.Context(), SettingRegistrationOpen, next); err != nil {
		a.Auth.SetFlash(r, "error", "Gagal menyimpan pengaturan.")
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "REGISTRATION_TOGGLE", "settings", nil,
		boolToStatus(current), boolToStatus(!current), a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", msg)
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func boolToStatus(b bool) string {
	if b {
		return "open"
	}
	return "closed"
}

// ---------- profile (/profil) ----------

// ProfileGet renders the signed-in user's own profile: avatar, bio, and
// account facts. Citizens and staff share the same page.
func (a *App) ProfileGet(w http.ResponseWriter, r *http.Request) {
	u, _ := a.Store.GetUserByID(r.Context(), a.Auth.UserID(r))
	if u == nil {
		http.Redirect(w, r, "/masuk", http.StatusSeeOther)
		return
	}
	d := a.base(r, "Profil Saya")
	d["Profile"] = u
	d["RoleLabel"] = models.RoleLabels[u.Role]
	a.render(w, "page_profile.html", d)
}

// ProfileSave updates the display name and bio. The email stays managed by
// the dashboard so a citizen cannot edit their way into staff data.
func (a *App) ProfileSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	bio := strings.TrimSpace(r.FormValue("bio"))
	if fullName == "" || len(fullName) > 120 {
		a.Auth.SetFlash(r, "error", "Nama wajib diisi (maksimal 120 karakter).")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	if len(bio) > 500 {
		a.Auth.SetFlash(r, "error", "Bio maksimal 500 karakter.")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	if err := a.Store.UpdateUserProfile(r.Context(), uid, fullName, bio); err != nil {
		a.Auth.SetFlash(r, "error", "Gagal menyimpan profil.")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	a.Store.LogAudit(r.Context(), &uid, "UPDATE_PROFILE", "users", &uid, "", "", a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "Profil tersimpan.")
	http.Redirect(w, r, "/profil", http.StatusSeeOther)
}

// ProfileAvatar uploads a new profile picture through the same re-encode
// pipeline as report photos (type sniffed, EXIF stripped).
func (a *App) ProfileAvatar(w http.ResponseWriter, r *http.Request) {
	uid := a.Auth.UserID(r)
	old, _ := a.Store.GetUserByID(r.Context(), uid)
	if err := r.ParseMultipartForm(upload.MaxSize+1024*1024); err != nil {
		a.Auth.SetFlash(r, "error", "Ukuran foto terlalu besar.")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	fhs := r.MultipartForm.File["avatar"]
	if len(fhs) == 0 {
		a.Auth.SetFlash(r, "error", "Pilih foto terlebih dahulu.")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	path, err := upload.SaveImage(fhs[0], a.Cfg.UploadDir)
	if err != nil {
		a.Auth.SetFlash(r, "error", "Foto tidak valid. Gunakan JPG/PNG/WebP.")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	if old != nil && old.AvatarPath != "" {
		upload.DeleteIfExists(a.Cfg.UploadDir, old.AvatarPath)
	}
	if err := a.Store.SetUserAvatar(r.Context(), uid, path); err != nil {
		upload.DeleteIfExists(a.Cfg.UploadDir, path)
		a.Auth.SetFlash(r, "error", "Gagal menyimpan foto profil.")
		http.Redirect(w, r, "/profil", http.StatusSeeOther)
		return
	}
	a.Store.LogAudit(r.Context(), &uid, "UPDATE_AVATAR", "users", &uid, "", "", a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "Foto profil diperbarui.")
	http.Redirect(w, r, "/profil", http.StatusSeeOther)
}

// ---------- admin stats (/admin/stats) ----------

func (a *App) AdminStats(w http.ResponseWriter, r *http.Request) {
	status, _ := a.Store.ReportStatusTotals(r.Context())
	cats, _ := a.Store.ReportCategoryTotals(r.Context())
	daily, _ := a.Store.ReportDailyVolume(r.Context(), 14)
	src, _ := a.Store.SourceTotals(r.Context())
	d := a.base(r, "Statistik")
	d["StatusTotals"] = status
	d["CategoryTotals"] = cats
	d["DailyVolume"] = daily
	d["SourceTotals"] = src
	d["ActiveNav"] = "stats"
	a.render(w, "page_admin_stats.html", d)
}

// ---------- admin security (/admin/security) ----------

func (a *App) AdminSecurity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := int(atoi64(q.Get("page")))
	if page < 1 {
		page = 1
	}
	limit := 25
	search := strings.TrimSpace(q.Get("search"))
	list, total, _ := a.Store.ListAuditPaged(r.Context(), search, limit, (page-1)*limit)
	locked, _ := a.Store.CountLockedAccounts(r.Context())
	d := a.base(r, "Keamanan")
	d["Audit"] = list
	d["AuditTotal"] = total
	d["AuditPage"] = page
	d["AuditPages"] = (total + limit - 1) / limit
	d["FilterSearch"] = search
	d["LockedAccounts"] = locked
	d["RegistrationOpen"] = a.registrationEnabled(r.Context())
	d["ActiveNav"] = "security"
	a.render(w, "page_admin_security.html", d)
}
