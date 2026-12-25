// Package s3 adalah bagian kecil API S3 yang dipakai cadangan sandbox: alamat bertanda tangan, daftar, dan
// hapus. Cocok untuk Cloudflare R2, AWS S3, MinIO, dan penyimpanan lain yang mendukung Signature V4.
package s3

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
)

// Bucket adalah satu bucket beserta kuncinya. Kunci tidak pernah keluar dari controller; host hanya menerima
// alamat bertanda tangan untuk satu objek.
type Bucket struct {
	base              *url.URL // <endpoint>/<bucket>
	region            string
	accessKey, secret string
	http              *http.Client
}

func New(endpoint, bucket, region, accessKey, secret string) (*Bucket, error) {
	u, err := url.Parse(strings.TrimRight(endpoint, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
		return nil, errors.New("alamat S3 harus berbentuk https://host, tanpa nama bucket")
	}
	if bucket == "" || strings.Trim(bucket, "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		return nil, fmt.Errorf("nama bucket S3 tidak valid: %q", bucket)
	}
	u.Path = "/" + bucket // bukan JoinPath: tanpa path awal hasilnya tidak diawali "/", dan tanda tangannya salah
	return &Bucket{base: u, region: region, accessKey: accessKey, secret: secret, http: &http.Client{Timeout: 20 * time.Second}}, nil
}

// Presign mengembalikan alamat yang mengizinkan satu method atas satu objek selama ttl. key hanya boleh berisi
// huruf, angka, dan ./_-.
func (b *Bucket) Presign(method, key string, ttl time.Duration) string {
	return presign(b.base.JoinPath(key), method, b.region, b.accessKey, b.secret, time.Now(), ttl)
}

// presign: AWS Signature V4 lewat query string, dengan isi yang tidak ditandatangani.
func presign(u *url.URL, method, region, accessKey, secret string, now time.Time, ttl time.Duration) string {
	stamp := now.UTC().Format("20060102T150405Z")
	scope := stamp[:8] + "/" + region + "/s3/aws4_request"
	q := u.Query()
	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", accessKey+"/"+scope)
	q.Set("X-Amz-Date", stamp)
	q.Set("X-Amz-Expires", strconv.Itoa(int(ttl.Seconds())))
	q.Set("X-Amz-SignedHeaders", "host")
	query := strings.ReplaceAll(q.Encode(), "+", "%20")
	sum := sha256.Sum256([]byte(method + "\n" + u.EscapedPath() + "\n" + query + "\nhost:" + u.Host + "\n\nhost\nUNSIGNED-PAYLOAD"))
	key := []byte("AWS4" + secret)
	for _, part := range []string{stamp[:8], region, "s3", "aws4_request", "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(sum[:])} {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(part))
		key = m.Sum(nil)
	}
	out := *u
	out.RawQuery = query + "&X-Amz-Signature=" + hex.EncodeToString(key)
	return out.String()
}

func (b *Bucket) do(ctx context.Context, method string, u *url.URL) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, presign(u, method, b.region, b.accessKey, b.secret, time.Now(), 5*time.Minute), nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("S3 %s: %w", method, HideURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("S3 %s: %w", method, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, StatusError(method, resp.Status, body)
	}
	return body, nil
}

// StatusError memuat kode kesalahan S3 (mis. AccessDenied, NoSuchBucket) dari jawabannya.
func StatusError(method, status string, body []byte) error {
	var e struct{ Code string }
	_ = xml.Unmarshal(body, &e)
	return fmt.Errorf("S3 %s: %s", method, strings.TrimSpace(status+" "+e.Code))
}

// HideURL membuang alamat dari kesalahan net/http: alamat bertanda tangan sama dengan izin akses.
func HideURL(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return ue.Err
	}
	return err
}

// List mengembalikan semua key berawalan prefix.
func (b *Bucket) List(ctx context.Context, prefix string) (map[string]bool, error) {
	out, token := map[string]bool{}, ""
	for {
		u := *b.base
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		u.RawQuery = q.Encode()
		body, err := b.do(ctx, http.MethodGet, &u)
		if err != nil {
			return nil, err
		}
		var page struct {
			Contents              []struct{ Key string }
			IsTruncated           bool
			NextContinuationToken string
		}
		if err := xml.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("S3 GET: %w", err)
		}
		for _, c := range page.Contents {
			out[c.Key] = true
		}
		if token = page.NextContinuationToken; !page.IsTruncated || token == "" {
			return out, nil
		}
	}
}

// Delete menghapus keys. Yang sudah tidak ada bukan kesalahan.
func (b *Bucket) Delete(ctx context.Context, keys []string) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(16)
	for _, k := range keys {
		g.Go(func() error {
			_, err := b.do(ctx, http.MethodDelete, b.base.JoinPath(k))
			return err
		})
	}
	return g.Wait()
}
