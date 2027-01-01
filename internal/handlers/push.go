package handlers

import (
	"net/http"

	"civil-defense/internal/push"
)

func (a *App) PushDevice(w http.ResponseWriter, r *http.Request) {
	ctx, uid := r.Context(), a.Auth.UserID(r)
	endpoint := r.FormValue("endpoint")
	if !push.ValidEndpoint(endpoint) {
		http.Error(w, "Layanan push belum didukung.", 400)
		return
	}
	switch r.FormValue("action") {
	case "enable":
		if a.PushKey == "" {
			http.Error(w, "Push tidak aktif.", 503)
			return
		}
		res, err := a.Store.DB.ExecContext(ctx, `
			INSERT INTO push_devices(endpoint,user_id)
			SELECT ?,? WHERE (SELECT count(*) FROM push_devices WHERE user_id=?)<5
			   OR EXISTS(SELECT 1 FROM push_devices WHERE user_id=? AND endpoint=?)
			ON CONFLICT(endpoint) DO UPDATE SET user_id=excluded.user_id,failures=0,
				checked_until=datetime('now'),retry_at=datetime('now')`, endpoint, uid, uid, uid, endpoint)
		if err != nil {
			http.Error(w, "Gagal menyimpan perangkat.", 500)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			http.Error(w, "Batas lima perangkat tercapai.", 409)
			return
		}
		a.Auth.Sessions.Put(ctx, "push_endpoint", endpoint)
	case "disable":
		if _, err := a.Store.DB.ExecContext(ctx, "DELETE FROM push_devices WHERE endpoint=? AND user_id=?", endpoint, uid); err != nil {
			http.Error(w, "Gagal menonaktifkan.", 500)
			return
		}
		a.Auth.Sessions.Remove(ctx, "push_endpoint")
	default:
		http.Error(w, "Aksi tidak tersedia.", 400)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
