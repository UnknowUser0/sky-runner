package web

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

func (c *Console) forgeList(w http.ResponseWriter, r *http.Request) {
	base, err := c.baseURL(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.Forges.List(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	for i := range l {
		l[i].WebhookURL = base + "/webhook/" + strconv.FormatInt(l[i].ID, 10)
	}
	writeJSON(w, http.StatusOK, map[string]any{"forges": l})
}

// forgeConnect menambah koneksi, atau mengganti token bila server dan pemiliknya sudah terhubung.
func (c *Console) forgeConnect(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind    string `json:"kind"`
		BaseURL string `json:"base_url"`
		Owner   string `json:"owner"`
		Token   string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	id, err := c.Forges.Connect(ctx, in.Kind, in.BaseURL, in.Owner, in.Token)
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("koneksi forge disimpan lewat konsol", "forge", id, "kind", in.Kind, "url", in.BaseURL, "owner", in.Owner, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (c *Console) forgeDisconnect(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.Forges.Disconnect(ctx, id); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("koneksi forge diputus lewat konsol", "forge", id, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
