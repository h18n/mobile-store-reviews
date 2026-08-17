package api

import "net/http"

func (h *handlers) handleSource(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"app_name":            h.opts.AppName,
		"google_play_package": h.opts.GooglePlayPackage,
		"app_store_slug":      h.opts.AppStoreSlug,
		"app_store_id":        h.opts.AppStoreID,
		"app_store_country":   h.opts.AppStoreCountry,
	})
}
