package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

func officialDigestURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Host == "www.minecraft.net" {
		_, _, ok := parseBedrockURL(u)
		return ok
	}
	const prefix = terrariaAPI + "download/pc-dedicated-server/"
	return strings.HasPrefix(raw, prefix) && terrariaRelease.MatchString(strings.TrimPrefix(raw, prefix))
}

func (a *App) checkOfficialDigest(ctx context.Context, raw, digest string) error {
	tx, err := a.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO official_download_digests(url,sha256)
   VALUES(?,?) ON CONFLICT(url) DO NOTHING`, raw, digest); err != nil {
		return err
	}
	var expected string
	if err = tx.QueryRowContext(ctx, `SELECT sha256 FROM official_download_digests WHERE url=?`, raw).Scan(&expected); err != nil {
		return err
	}
	if expected == digest {
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, `UPDATE official_download_digests SET pending_sha256=? WHERE url=?`, digest, raw); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return fmt.Errorf("official archive changed at %s (new SHA-256 %s); verify it separately before approving on the host", raw, digest)
}

// ApproveOfficialDownload is a local host CLI operation. It requires the exact
// URL and digest from a previously blocked download.
func (a *App) ApproveOfficialDownload(raw, digest string) error {
	digest = strings.ToLower(strings.TrimSpace(digest))
	decoded, err := hex.DecodeString(digest)
	if !officialDigestURL(raw) || err != nil || len(decoded) != 32 {
		return errors.New("enter an official Bedrock or Terraria archive URL and a SHA-256 digest")
	}
	res, err := a.DB.Exec(`UPDATE official_download_digests SET sha256=pending_sha256,pending_sha256=''
   WHERE url=? AND pending_sha256=?`, raw, digest)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return errors.New("no pending download matches the URL and SHA-256 digest")
	}
	return err
}
