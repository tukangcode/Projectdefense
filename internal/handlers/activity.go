package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

func activityPage(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 || page > 1000000 {
		return 1
	}
	return page
}

func paginate(d pageData, path string, page int, list []store.Activity, status string) {
	link := func(n int) string { return fmt.Sprintf("%s?page=%d&status=%s", path, n, status) }
	if page > 1 {
		d["Prev"] = link(page - 1)
	}
	if len(list) > 20 {
		d["Next"] = link(page + 1)
		list = list[:20]
	}
	d["Items"] = list
	d["Filter"] = status
}

func (a *App) MyReports(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	page := activityPage(r)
	status := r.URL.Query().Get("status")
	if !models.ValidStatus(status) && status != "ditolak" {
		status = ""
	}
	raw := chi.URLParam(r, "id")
	id := atoi64(raw)
	if raw != "" {
		if id < 1 {
			http.NotFound(w, r)
			return
		}
		page, status = 1, ""
	}
	uid := a.Auth.UserID(r)
	list, err := a.Store.MyReports(r.Context(), uid, id, status, (page-1)*20)
	if err != nil {
		http.Error(w, "Laporan tidak tersedia.", 500)
		return
	}
	d := a.base(r, "Laporan Saya")
	if id != 0 {
		if len(list) != 1 {
			http.NotFound(w, r)
			return
		}
		d["Ticket"] = list[0]
		if list[0].Status != "ditolak" {
			d["Details"], err = a.Store.OwnDetails(r.Context(), id, uid)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			d["Events"], err = a.Store.Timeline(r.Context(), id, true)
			if err != nil {
				http.Error(w, "Riwayat tidak tersedia.", 500)
				return
			}
		}
	}
	paginate(d, "/laporan-saya", page, list, status)
	a.render(w, "my_reports.html", d)
}

func (a *App) AdminActivity(w http.ResponseWriter, r *http.Request) {
	kind := r.FormValue("kind")
	if kind != "update" && kind != "correction" && kind != "question" {
		http.Error(w, "Jenis tidak sesuai.", 400)
		return
	}
	a.saveActivity(w, r, kind)
}

func (a *App) Reply(w http.ResponseWriter, r *http.Request) {
	a.saveActivity(w, r, "reply")
}

func (a *App) saveActivity(w http.ResponseWriter, r *http.Request, kind string) {
	id := atoi64(chi.URLParam(r, "id"))
	uid := a.Auth.UserID(r)
	msg := strings.TrimSpace(r.FormValue("message"))
	rev := atoi64(r.FormValue("revision"))
	if id < 1 || rev < 1 || msg == "" || len([]rune(msg)) > 1000 {
		http.Error(w, "Tulis pesan sepanjang 1–1.000 karakter.", 400)
		return
	}
	if err := a.Store.AddActivity(r.Context(), id, rev, uid, kind, msg); err != nil {
		http.Error(w, "Laporan berubah atau tindakan tidak tersedia. Muat ulang halaman.", 409)
		return
	}
	a.Store.LogAudit(r.Context(), &uid, "TIMELINE_"+strings.ToUpper(kind), "reports", &id, "", "", a.clientIP(r), r.UserAgent())
	if kind == "update" || kind == "correction" {
		a.notifyMap("report_update")
	}
	path := fmt.Sprintf("/admin/reports/%d/edit", id)
	if kind == "reply" {
		path = fmt.Sprintf("/laporan-saya/%d", id)
	}
	a.Auth.SetFlash(r, "success", "Pesan tersimpan di riwayat laporan.")
	http.Redirect(w, r, path, http.StatusSeeOther)
}

func (a *App) Notifications(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	page := activityPage(r)
	ctx, uid := r.Context(), a.Auth.UserID(r)
	prefs, err := a.Store.Preferences(ctx, uid)
	list, listErr := a.Store.Inbox(ctx, uid, (page-1)*20)
	cats, catErr := a.Store.ListCategories(ctx, true)
	count, countErr := a.Store.Unread(ctx, uid)
	if err != nil || listErr != nil || catErr != nil || countErr != nil {
		http.Error(w, "Notifikasi tidak tersedia.", 500)
		return
	}
	d := a.base(r, "Notifikasi")
	d["PushKey"] = a.PushKey
	d["PushActive"] = a.Auth.Sessions.GetString(ctx, "push_endpoint") != ""
	d["Prefs"], d["Categories"], d["Unread"] = prefs, cats, count
	paginate(d, "/notifikasi", page, list, "")
	a.render(w, "inbox.html", d)
}

func (a *App) AlertPreferences(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cat, err := strconv.ParseInt(r.FormValue("category"), 10, 64)
	minimum, minErr := strconv.Atoi(r.FormValue("minimum"))
	p := store.Preferences{Frequency: r.FormValue("frequency"), Region: strings.TrimSpace(r.FormValue("region")),
		Category: cat, Minimum: minimum, Updates: r.FormValue("updates") == "1"}
	valid := p.Frequency == "live" || p.Frequency == "daily" || p.Frequency == "off"
	if cat > 0 {
		c, e := a.Store.GetCategory(ctx, cat)
		valid = valid && e == nil && c != nil && c.IsActive
	}
	if !valid || err != nil || cat < 0 || minErr != nil || minimum < 0 || minimum > 2 ||
		!validRegionName(p.Region, a.Store.ListRegionNames(ctx)) {
		http.Error(w, "Periksa pengaturan langganan.", 400)
		return
	}
	if err := a.Store.SavePreferences(ctx, a.Auth.UserID(r), p); err != nil {
		http.Error(w, "Gagal menyimpan langganan.", 500)
		return
	}
	a.Auth.SetFlash(r, "success", "Preferensi notifikasi disimpan.")
	http.Redirect(w, r, "/notifikasi", http.StatusSeeOther)
}

func (a *App) ReadAlert(w http.ResponseWriter, r *http.Request) {
	raw := r.FormValue("id")
	id := atoi64(raw)
	if raw != "all" && id < 1 {
		http.Error(w, "Pilihan tidak sesuai.", 400)
		return
	}
	if err := a.Store.MarkRead(r.Context(), a.Auth.UserID(r), id); err != nil {
		http.Error(w, "Gagal menyimpan.", 500)
		return
	}
	http.Redirect(w, r, "/notifikasi", http.StatusSeeOther)
}

func (a *App) AlertCount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	n, err := a.Store.Unread(r.Context(), a.Auth.UserID(r))
	if err != nil {
		http.Error(w, "Tidak tersedia.", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{"unread": n})
}
