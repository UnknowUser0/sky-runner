package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/UnknowUser0/sky-runner/internal/images"
	"github.com/jackc/pgx/v5"
)

// canRunSQL: host h dipilih untuk image itu dan image-nya sudah terpasang.
func canRunSQL(image string) string {
	return `(` + image + ` = ANY(h.images) AND CASE WHEN h.image_state IS NULL THEN ` + image + ` = '` + images.Default + `'
	  ELSE EXISTS (SELECT 1 FROM jsonb_array_elements(h.image_state) e WHERE e->>'id' = ` + image + ` AND e->>'version' <> '') END)`
}

// HostImage adalah satu baris katalog image menurut sebuah host.
type HostImage struct {
	images.Status
	Selected bool   `json:"selected"`
	Emulated bool   `json:"emulated"`
	Blocked  string `json:"blocked"` // alasan image ini tidak bisa dipilih; "" = bisa
}

// beforeDebian: agent yang belum mengenal image Debian.
var beforeDebian = regexp.MustCompile(`^v?0\.[0-8]\.`)

// blocked menjelaskan kenapa host tidak bisa menjalankan image, "" bila bisa.
func blocked(hostArch, agentVersion string, reported bool, id string) string {
	switch {
	case images.Files(hostArch, id) == nil:
		return "Host ini tidak bisa menjalankan image " + images.Label(id) + "."
	case !reported && id != images.Default:
		return "Agent di host ini belum mendukung pilihan image. Upgrade agent dulu."
	case strings.HasPrefix(id, "debian-") && beforeDebian.MatchString(agentVersion):
		return "Agent di host ini belum mengenal image ini. Upgrade agent dulu."
	}
	return ""
}

// hostArch: agent yang belum melaporkan arsitektur pasti x86 (dulu hanya itu yang didukung).
func hostArch(info json.RawMessage) string {
	var i struct {
		Arch string `json:"arch"`
	}
	_ = json.Unmarshal(info, &i)
	if i.Arch == "" {
		return "amd64"
	}
	return i.Arch
}

func hostImages(info json.RawMessage, agentVersion string, wanted []string, state []images.Status) []HostImage {
	arch := hostArch(info)
	out := make([]HostImage, 0, len(images.All))
	for _, id := range images.All {
		h := HostImage{Status: images.Status{ID: id}, Selected: slices.Contains(wanted, id),
			Emulated: images.Emulated(arch, id), Blocked: blocked(arch, agentVersion, state != nil, id)}
		if i := slices.IndexFunc(state, func(s images.Status) bool { return s.ID == id }); i >= 0 {
			h.Status = state[i]
		}
		out = append(out, h)
	}
	return out
}

// SetHostImages mengganti daftar image yang boleh dijalankan host. Agent mengunduh yang
// baru, dan menghapus yang tidak dipilih lagi setelah satu jam.
func (s *Store) SetHostImages(ctx context.Context, id string, ids []string) error {
	var info json.RawMessage
	var reported bool
	var version string
	if err := s.Pool.QueryRow(ctx, `SELECT info, image_state IS NOT NULL, agent_version FROM hosts WHERE id = $1 AND status <> 'revoked'`, id).Scan(&info, &reported, &version); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	pick := []string{}
	for _, i := range ids {
		if images.Arch(i) == "" {
			return fmt.Errorf("%w: image %q tidak dikenal", ErrInvalidValue, i)
		}
		if why := blocked(hostArch(info), version, reported, i); why != "" {
			return fmt.Errorf("%w: %s", ErrConflict, why)
		}
		if !slices.Contains(pick, i) {
			pick = append(pick, i)
		}
	}
	_, err := s.Pool.Exec(ctx, `UPDATE hosts SET images = $2 WHERE id = $1`, id, pick)
	return err
}

// ReportHostImages menyimpan keadaan image dari agent dan mengembalikan image yang dipilih admin.
func (s *Store) ReportHostImages(ctx context.Context, hostID string, state []images.Status) (wanted []string, err error) {
	known := []images.Status{}
	for _, st := range state {
		if images.Arch(st.ID) != "" {
			st.Error = truncate(st.Error, 500)
			known = append(known, st)
		}
	}
	b, err := json.Marshal(known)
	if err != nil {
		return nil, err
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE hosts SET image_state = $2::jsonb WHERE id = $1 AND image_state IS DISTINCT FROM $2::jsonb`, hostID, string(b)); err != nil {
		return nil, err
	}
	err = s.Pool.QueryRow(ctx, `SELECT images FROM hosts WHERE id = $1`, hostID).Scan(&wanted)
	return wanted, err
}
