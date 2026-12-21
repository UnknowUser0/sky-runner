package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OAuth menangani login user lewat GitHub App (user-to-server). Token user hanya
// dipakai sesaat saat login untuk mengenali akun dan instalasinya; tidak disimpan.
type OAuth struct {
	WebURL     string // https://github.com
	APIURL     string // https://api.github.com
	APIVersion string
	HTTP       *http.Client
}

func (o *OAuth) client() *http.Client {
	if o.HTTP != nil {
		return o.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// AuthorizeURL: alamat GitHub tempat user menyetujui login.
func (o *OAuth) AuthorizeURL(clientID, redirect, state string) string {
	q := url.Values{"client_id": {clientID}, "redirect_uri": {redirect}, "state": {state}}
	return strings.TrimRight(o.WebURL, "/") + "/login/oauth/authorize?" + q.Encode()
}

// Exchange menukar code dengan access token user.
func (o *OAuth) Exchange(ctx context.Context, clientID, secret, code, redirect string) (string, error) {
	form := url.Values{"client_id": {clientID}, "client_secret": {secret}, "code": {code}, "redirect_uri": {redirect}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.WebURL, "/")+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sky-runner")
	resp, err := o.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("github oauth: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var out struct {
		Token string `json:"access_token"`
		Err   string `json:"error"`
		Desc  string `json:"error_description"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github oauth: status %d", resp.StatusCode)
	}
	if out.Token == "" {
		return "", fmt.Errorf("github menolak login: %s", firstNonEmpty(out.Desc, out.Err))
	}
	return out.Token, nil
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return "tidak diketahui"
}

func (o *OAuth) get(ctx context.Context, token, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(o.APIURL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", o.APIVersion)
	req.Header.Set("User-Agent", "sky-runner")
	resp, err := o.client().Do(req)
	if err != nil {
		return fmt.Errorf("github %s: %w", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return &APIError{Status: resp.StatusCode, Method: "GET", Path: path, Body: string(raw[:min(len(raw), 200)])}
	}
	return json.Unmarshal(raw, out)
}

// GitHubUser adalah identitas user yang login.
type GitHubUser struct {
	ID     int64  `json:"id"`
	Login  string `json:"login"`
	Avatar string `json:"avatar_url"`
}

func (o *OAuth) User(ctx context.Context, token string) (*GitHubUser, error) {
	var u GitHubUser
	if err := o.get(ctx, token, "/user", &u); err != nil {
		return nil, err
	}
	if u.ID == 0 || u.Login == "" {
		return nil, errors.New("github: data user tidak lengkap")
	}
	return &u, nil
}

// Installation adalah instalasi App yang bisa diakses user.
type Installation struct {
	ID    int64
	Login string
	Type  string
}

// Installations mengambil instalasi App ini yang bisa diakses user (maks 300).
func (o *OAuth) Installations(ctx context.Context, token string) ([]Installation, error) {
	var all []Installation
	for page := 1; page <= 3; page++ {
		var out struct {
			Installations []struct {
				ID      int64 `json:"id"`
				Account struct {
					Login string `json:"login"`
					Type  string `json:"type"`
				} `json:"account"`
			} `json:"installations"`
		}
		if err := o.get(ctx, token, fmt.Sprintf("/user/installations?per_page=100&page=%d", page), &out); err != nil {
			return nil, err
		}
		for _, i := range out.Installations {
			all = append(all, Installation{ID: i.ID, Login: i.Account.Login, Type: i.Account.Type})
		}
		if len(out.Installations) < 100 {
			break
		}
	}
	return all, nil
}

// Repo adalah repo yang bisa diakses satu instalasi.
type Repo struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}

// InstallationRepos mengambil repo yang diberikan ke instalasi (maks 1000).
func (c *Client) InstallationRepos(ctx context.Context, installationID int64) ([]Repo, error) {
	var all []Repo
	for page := 1; page <= 10; page++ {
		var out struct {
			Repositories []Repo `json:"repositories"`
		}
		if err := c.asInstallation(ctx, installationID, http.MethodGet, fmt.Sprintf("/installation/repositories?per_page=100&page=%d", page), nil, http.StatusOK, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Repositories...)
		if len(out.Repositories) < 100 {
			break
		}
	}
	return all, nil
}
