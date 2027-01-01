package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

// AdminCategories lists categories with report counts and the edit form.
func (a *App) AdminCategories(w http.ResponseWriter, r *http.Request) {
	list, _ := a.Store.ListCategories(r.Context(), false)

	d := a.base(r, "Kategori")
	d["Categories"] = list
	d["ActiveNav"] = "categories"
	d["Counts"] = a.categoryCounts(r)
	d["Edit"] = &models.Category{IsActive: true, Color: "#0d6efd", Icon: "geo-alt"}

	if id := atoi64(r.URL.Query().Get("edit")); id > 0 {
		if cat, _ := a.Store.GetCategory(r.Context(), id); cat != nil {
			d["Edit"] = cat
			d["IsEdit"] = true
		}
	}
	a.render(w, "page_admin_categories.html", d)
}

// AdminCategorySave creates or updates a category.
func (a *App) AdminCategorySave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := atoi64(r.FormValue("id"))
	backURL := "/admin/categories"
	if id > 0 {
		backURL += "?edit=" + strconv.FormatInt(id, 10)
	}

	name := strings.TrimSpace(r.FormValue("name"))
	// Note: store.Slugify("") returns a "zone-<unix>" fallback, so feed it the
	// name when the slug field is empty instead of slugifying "" directly.
	rawSlug := strings.TrimSpace(r.FormValue("slug"))
	if rawSlug == "" {
		rawSlug = name
	}
	slug := store.Slugify(rawSlug)
	color := strings.TrimSpace(r.FormValue("color"))
	icon := strings.TrimSpace(r.FormValue("icon"))
	if color == "" {
		color = "#0d6efd"
	}
	if icon == "" {
		icon = "geo-alt"
	}

	cat := &models.Category{
		ID:          id,
		Name:        name,
		Slug:        slug,
		Color:       color,
		Icon:        icon,
		Description: strings.TrimSpace(r.FormValue("description")),
		IsActive:    r.FormValue("is_active") == "1" || r.FormValue("is_active") == "on",
		SortOrder:   int(atoi64(r.FormValue("sort_order"))),
	}
	if ttlStr := strings.TrimSpace(r.FormValue("default_ttl_hours")); ttlStr != "" {
		if n, err := strconv.Atoi(ttlStr); err == nil && n > 0 {
			cat.DefaultTTLHours = &n
		}
	}

	if name == "" || slug == "" {
		a.Auth.SetFlash(r, "error", "Nama kategori wajib diisi.")
		http.Redirect(w, r, backURL, http.StatusSeeOther)
		return
	}
	if taken, _ := a.Store.CategorySlugTaken(r.Context(), slug, id); taken {
		a.Auth.SetFlash(r, "error", "Slug sudah dipakai kategori lain.")
		http.Redirect(w, r, backURL, http.StatusSeeOther)
		return
	}

	uid := a.Auth.UserID(r)
	if id > 0 {
		if err := a.Store.UpdateCategory(r.Context(), cat); err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "UPDATE", "categories", &id, "", cat.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Kategori diperbarui.")
			a.notifyMap("category")
		}
	} else {
		newID, err := a.Store.CreateCategory(r.Context(), cat)
		if err != nil {
			a.Auth.SetFlash(r, "error", err.Error())
		} else {
			a.Store.LogAudit(r.Context(), &uid, "CREATE", "categories", &newID, "", cat.Name, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Kategori ditambahkan.")
			a.notifyMap("category")
		}
	}
	http.Redirect(w, r, "/admin/categories", http.StatusSeeOther)
}

// AdminCategoryDelete removes a category unless reports still use it.
func (a *App) AdminCategoryDelete(w http.ResponseWriter, r *http.Request) {
	id := atoi64(chi.URLParam(r, "id"))
	err := a.Store.DeleteCategory(r.Context(), id)
	if errors.Is(err, store.ErrCategoryInUse) {
		a.Auth.SetFlash(r, "error", "Kategori masih dipakai laporan — pindahkan laporan dulu.")
		http.Redirect(w, r, "/admin/categories", http.StatusSeeOther)
		return
	}
	if err != nil {
		a.Auth.SetFlash(r, "error", err.Error())
		http.Redirect(w, r, "/admin/categories", http.StatusSeeOther)
		return
	}
	uid := a.Auth.UserID(r)
	a.Store.LogAudit(r.Context(), &uid, "DELETE", "categories", &id, "", "", a.clientIP(r), r.UserAgent())
	a.notifyMap("category_delete")
	a.Auth.SetFlash(r, "success", "Kategori dihapus.")
	http.Redirect(w, r, "/admin/categories", http.StatusSeeOther)
}

// categoryCounts maps category id -> number of reports.
func (a *App) categoryCounts(r *http.Request) map[int64]int {
	counts, _ := a.Store.CategoryReportCounts(r.Context())
	if counts == nil {
		counts = map[int64]int{}
	}
	return counts
}
