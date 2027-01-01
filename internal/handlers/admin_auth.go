package handlers

import (
	"net/http"
)

func (a *App) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	stats, _ := a.Store.HomeStats(r.Context())
	recent, _ := a.Store.RecentReports(r.Context(), 5)
	// also include completed in admin recent — use list
	list, _, _ := a.Store.ListReportsAdmin(r.Context(), "", "", 0, "", 5, 0)
	if len(list) > 0 {
		recent = list
	}
	user, _ := a.Store.GetUserByID(r.Context(), a.Auth.UserID(r))
	d := a.base(r, "Dashboard")
	d["Stats"] = stats
	d["Recent"] = recent
	d["User"] = user
	d["ActiveNav"] = "dashboard"
	a.render(w, "page_admin_dash.html", d)
}
